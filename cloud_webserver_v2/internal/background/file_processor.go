package background

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hytech-racing/cloud-webserver-v2/internal/database"
	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"github.com/hytech-racing/cloud-webserver-v2/internal/utils"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
)

type McapStatus string

// The current status of a file processor job is one of these statuses
const (
	StatusPending    McapStatus = "pending"
	StatusProcessing McapStatus = "processing"
	StatusCompleted  McapStatus = "completed"
	StatusFailed     McapStatus = "failed"
)

var (
	ErrInsufficientCapacity = errors.New("not enough file capacity to stage the run's mcap")
	ErrConversionInProgress = errors.New("a conversion is already in progress for this run")
)

const fileProcessorWorkerCount = 3

type FileJobProcessor interface {
	ProcessFileJob(fp *FileProcessor, job *FileJob) error
}

type FileProcessor struct {
	dbClient *database.DatabaseClient
	s3Repository *s3.S3Repository
	fileQueueChan chan *FileJob
	// Signals if the FileProcessor needs to stop; mainly for graceful shutdowns
	stopChan chan bool
	directory string
	// Estimated total file size
	MiddlewareEstimatedSize atomic.Int64
	// The actual size of the stored FileProcessor files controlled by the FileProcessor
	// We use this in combination to the middleware estimated size because at certain points of
	// file processing (for example if a FileProcessor is handling multiple mile uploads at once)
	// the size being used at the middleware is not accurate when purely basing it off of the TotalSize
	// Every once in a while, the TotalSize and MiddlewareEstimatedSize are sycned
	TotalSize atomic.Int64
	pendingMcapFileUploads map[string]string
	pendingRerunConversions map[primitive.ObjectID]struct{}
	processingWg sync.WaitGroup // Makes sure we complete the last task before gracefuly exiting
	mu sync.RWMutex
	maxTotalSize int64
	mcapStatusBroadcaster *McapStatusBroadcaster
}

type FileJob struct {
	Processor FileJobProcessor
	CreatedAt time.Time
	UpdatedAt time.Time
	Date time.Time
	ID string
	Filename string
	Status McapStatus
	// Absolute Path of the file to process
	FilePath string
	// Directory of the file to process
	FileDir string
	// The S3 key the client uploaded this file to
	SourceS3Key string
	Size int64
	// Whether this file job is running on an already-uploaded file
	ReusedLocalCopy bool
	Hidden bool
}

func NewFileProcessor(uploadDir string, maxTotalSize int64, dbClient *database.DatabaseClient, s3Repository *s3.S3Repository) (*FileProcessor, error) {
	err := os.MkdirAll(uploadDir, 0o755)
	if err != nil {
		return nil, fmt.Errorf("failed to create upload directory: %v", err)
	}

	fp := &FileProcessor{
		directory:               uploadDir,
		fileQueueChan:           make(chan *FileJob, 100),
		stopChan:                make(chan bool),
		processingWg:            sync.WaitGroup{},
		mu:                      sync.RWMutex{},
		maxTotalSize:            maxTotalSize,
		dbClient:                dbClient,
		s3Repository:            s3Repository,
		mcapStatusBroadcaster:   NewMcapStatusBroadcaster(),
		pendingMcapFileUploads:  make(map[string]string),
		pendingRerunConversions: make(map[primitive.ObjectID]struct{}),
	}

	var totalSize int64
	err = filepath.Walk(uploadDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	fp.TotalSize.Store(totalSize)
	go fp.syncTotalSize()

	return fp, nil
}

func (fp *FileProcessor) EnqueueS3Object(objectKey, filename string, size int64, processor FileJobProcessor, hidden bool) (*FileJob, error) {
	if !fp.HasCapacityFor(size) {
		return nil, ErrInsufficientCapacity
	}

	job := fp.newFileJob(objectKey, filename, size, processor)
	job.Hidden = hidden

	log.Printf("job put in queue for direct upload %v, %v", objectKey, job.ID)
	fp.queueJob(job)

	return job, nil
}

func (fp *FileProcessor) EnqueueRerunConversion(vehicleRunID primitive.ObjectID, mcapFile models.FileModel, size int64) (*FileJob, error) {
	if !fp.HasCapacityFor(size) {
		return nil, ErrInsufficientCapacity
	}

	fp.mu.Lock()
	if _, exists := fp.pendingRerunConversions[vehicleRunID]; exists {
		fp.mu.Unlock()
		return nil, ErrConversionInProgress
	}
	fp.pendingRerunConversions[vehicleRunID] = struct{}{}
	fp.mu.Unlock()

	fileName := mcapFile.FileName
	if fileName == "" {
		// Older database entries may not have stored a file name.
		fileName = filepath.Base(mcapFile.FilePath)
	}

	job := fp.newFileJob(mcapFile.FilePath, fileName, size, &PostProcessMCAPUploadJob{RerunOf: &vehicleRunID})

	log.Printf("re-conversion queued for vehicle run %v, %v", vehicleRunID.Hex(), job.ID)
	fp.queueJob(job)

	return job, nil
}

func (fp *FileProcessor) newFileJob(sourceS3Key, filename string, size int64, processor FileJobProcessor) *FileJob {
	id := fmt.Sprintf("job_%s", primitive.NewObjectID().Hex())
	now := time.Now()

	return &FileJob{
		ID:          id,
		Filename:    filename,
		Size:        size,
		Status:      StatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
		FilePath:    filepath.Join(fp.directory, fmt.Sprintf("%s_%s", id, filename)),
		FileDir:     fp.directory,
		SourceS3Key: sourceS3Key,
		Date:        now, // TODO: Change to date gotten from MCAP
		Processor:   processor,
	}
}

func (fp *FileProcessor) queueJob(job *FileJob) {
	fp.TotalSize.Add(job.Size)
	fp.MiddlewareEstimatedSize.Add(job.Size)
	fp.fileQueueChan <- job
}

func (fp *FileProcessor) HasCapacityFor(size int64) bool {
	currentSize := fp.TotalSize.Load()
	if estimated := fp.MiddlewareEstimatedSize.Load(); estimated > currentSize {
		currentSize = estimated
	}
	return currentSize+size <= fp.maxTotalSize
}

func (fp *FileProcessor) downloadAndStageMCAP(ctx context.Context, job *FileJob) (*float64, string, error) {
	if hash, durationSeconds, ok := pullFromArchive(job); ok {
		return durationSeconds, hash, nil
	}

	file, err := os.Create(job.FilePath)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()

	downloaded, err := fp.s3Repository.DownloadObject(ctx, job.SourceS3Key, file)
	if err != nil {
		return nil, "", err
	}

	if downloaded != job.Size {
		return nil, "", fmt.Errorf("staged file %v has %d bytes, expected %d", file.Name(), downloaded, job.Size)
	}

	durationSeconds, err := utils.McapDurationSeconds(io.NewSectionReader(file, 0, job.Size))
	if err != nil {
		log.Printf("could not read MCAP duration for %v: %v", job.FilePath, err)
	}

	fileHash, err := utils.CreateFileHash(file)
	return durationSeconds, fileHash, err
}

// pullFromArchive points the job at the MCAP a previous conversion archived in the run
// metadata volume, returning its hash and duration.
func pullFromArchive(job *FileJob) (string, *float64, bool) {
	localPath := filepath.Join(RUN_METADATA_DIR, job.SourceS3Key)

	info, err := os.Stat(localPath)
	if err != nil || info.Size() != job.Size {
		return "", nil, false
	}

	file, err := os.Open(localPath)
	if err != nil {
		return "", nil, false
	}
	defer file.Close()

	hash, err := utils.CreateFileHash(file)
	if err != nil {
		return "", nil, false
	}

	durationSeconds, err := utils.McapDurationSeconds(io.NewSectionReader(file, 0, job.Size))
	if err != nil {
		log.Printf("could not read MCAP duration for %v: %v", localPath, err)
	}

	job.FilePath = localPath
	job.ReusedLocalCopy = true
	log.Printf("reusing archived copy %v for job %v", localPath, job.ID)

	return hash, durationSeconds, true
}

// finishJob removes the job's staged file and releases the space it occupied. It runs
// exactly once per processed job, whether the job succeeded or failed.
func (fp *FileProcessor) finishJob(job *FileJob) {
	// A reused archived copy is shared with later jobs, so only a file this job staged is removed.
	if !job.ReusedLocalCopy {
		if err := os.Remove(job.FilePath); err != nil && !os.IsNotExist(err) {
			log.Printf("failed to remove processed file %v: %v", job.FilePath, err)
		}
	}
	fp.TotalSize.Add(-job.Size)
	fp.MiddlewareEstimatedSize.Add(-job.Size)

	if rerun, ok := job.Processor.(*PostProcessMCAPUploadJob); ok && rerun.RerunOf != nil {
		fp.mu.Lock()
		delete(fp.pendingRerunConversions, *rerun.RerunOf)
		fp.mu.Unlock()
	}
}

// jobWorker processes queued jobs until the processor stops.
func (fp *FileProcessor) jobWorker(ctx context.Context) {
	defer fp.processingWg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		case <-fp.stopChan:
			return
		case job := <-fp.fileQueueChan:
			if err := job.Processor.ProcessFileJob(fp, job); err != nil {
				fp.broadcastFileUploadError(job, err)
			}
		}
	}
}

func (fp *FileProcessor) broadcastFileUploadStart(job *FileJob) {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	log.Printf("MCAP File %v is being uploaded.", job.Filename)
	job.Status = StatusProcessing
	job.UpdatedAt = time.Now()
	fp.pendingMcapFileUploads[job.ID] = job.Filename
	fp.mcapStatusBroadcaster.Broadcast(McapStatusEvent{
		Status: StatusProcessing,
		Name:   job.Filename,
	})
}

func (fp *FileProcessor) broadcastFileUploadError(job *FileJob, error error) {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	log.Printf("MCAP File %v did not upload. Error: %v", job.Filename, error)
	job.Status = StatusFailed
	job.UpdatedAt = time.Now()
	delete(fp.pendingMcapFileUploads, job.ID)
	fp.mcapStatusBroadcaster.Broadcast(McapStatusEvent{
		Status: StatusFailed,
		Name:   job.Filename,
		Error:  error.Error(),
	})
}

func (fp *FileProcessor) broadcastFileUploadEnd(job *FileJob, ctx context.Context, vehicleRunModel *models.VehicleRunModel) {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	log.Printf("File %v is marked as done", job.Filename)
	job.Status = StatusCompleted
	job.UpdatedAt = time.Now()
	delete(fp.pendingMcapFileUploads, job.ID)
	fp.mcapStatusBroadcaster.Broadcast(McapStatusEvent{
		Status: StatusCompleted,
		Data:   models.VehicleRunSerialize(ctx, fp.s3Repository, *vehicleRunModel),
	})
}

func (fp *FileProcessor) GetPendingMcapUploads() []string {
	fp.mu.Lock()
	defer fp.mu.Unlock()
	fileUploads := make([]string, 0, len(fp.pendingMcapFileUploads))
	for _, fileUpload := range fp.pendingMcapFileUploads {
		fileUploads = append(fileUploads, fileUpload)
	}
	return fileUploads
}

func (fp *FileProcessor) SubscribeToMcapStatus() chan []byte {
	return fp.mcapStatusBroadcaster.Subscribe()
}

func (fp *FileProcessor) UnsubscribeFromMcapStatus(subscriber chan []byte) {
	fp.mcapStatusBroadcaster.Unsubscribe(subscriber)
}

// Start starts the FileProcessor's workers.
func (fp *FileProcessor) Start(ctx context.Context) {
	for i := 0; i < fileProcessorWorkerCount; i++ {
		fp.processingWg.Add(1)
		go fp.jobWorker(ctx)
	}
}

// Stop stops the file processor and waits for up to fileProcessorWorkerCount in-flight jobs.
func (fp *FileProcessor) Stop() {
	close(fp.stopChan)
	fp.processingWg.Wait()
}

// MaxTotalSize returns the max size allocated to the FileProcessor
func (fp *FileProcessor) MaxTotalSize() int64 {
	return fp.maxTotalSize
}

// syncTotalSize syncs the queued file size between the middleware's estimate and the actual size
func (fp *FileProcessor) syncTotalSize() {
	for {
		time.Sleep(1 * time.Minute)
		fp.MiddlewareEstimatedSize.CompareAndSwap(fp.MiddlewareEstimatedSize.Load(), fp.TotalSize.Load())
	}
}

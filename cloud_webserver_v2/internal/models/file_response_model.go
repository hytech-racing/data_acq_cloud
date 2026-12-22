package models

import (
	"context"

	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
)

// FileModel contains the information for a file (object) stored on S3
type FileModel struct {
	AwsBucket       string   `bson:"aws_bucket"`
	FilePath        string   `bson:"file_path"`
	FileName        string   `bson:"file_name"`
	FileHash        string   `bson:"file_hash,omitempty"` // SHA-256 hash
	DurationSeconds *float64 `bson:"duration_seconds,omitempty"`
}

// FileModel contains the information for a serialized response of a file (object) stored on S3
type FileModelResponse struct {
	SignedUrl       string   `json:"signed_url"`
	FileName        string   `json:"file_name"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
}

func getFileResponse(ctx context.Context, s3Repo *s3.S3Repository, file FileModel) FileModelResponse {
	return FileModelResponse{
		SignedUrl:       s3Repo.GetSignedUrl(ctx, s3Repo.Bucket(), file.FilePath),
		FileName:        file.FileName,
		DurationSeconds: file.DurationSeconds,
	}
}

func getFileResponses(ctx context.Context, s3Repo *s3.S3Repository, files []FileModel) []FileModelResponse {
	outFiles := make([]FileModelResponse, len(files))
	for idx, file := range files {
		outFiles[idx] = getFileResponse(ctx, s3Repo, file)
	}

	return outFiles
}
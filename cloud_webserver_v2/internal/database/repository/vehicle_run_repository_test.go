package repository

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestBuildSessionUpdate(t *testing.T) {
	id := primitive.NewObjectID()
	date := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	run := &models.VehicleRunModel{
		Id:        id,
		Date:      date,
		CarModel:  "HT09",
		SessionId: "abc123",
		McapFiles: []models.FileModel{{FileName: "12_general.mcap", Stream: "general"}},
		MatFiles:  []models.FileModel{{FileName: "12_general.h5"}},
		ContentFiles: map[string][]models.FileModel{
			"vn_lat_lon_plot": {{FileName: "12_general_LatLon.png"}},
		},
	}

	update := buildSessionUpdate(run)

	setOnInsert := update["$setOnInsert"].(bson.M)
	if setOnInsert["_id"] != id || setOnInsert["car_model"] != "HT09" {
		t.Errorf("unexpected $setOnInsert: %v", setOnInsert)
	}
	if update["$min"].(bson.M)["date"] != date {
		t.Errorf("expected the run date to be kept with $min, got %v", update["$min"])
	}
	pushed := update["$push"].(bson.M)["mcap_files"].(bson.M)["$each"].([]models.FileModel)
	if len(pushed) != 1 || pushed[0].FileName != "12_general.mcap" {
		t.Errorf("unexpected pushed mcap files: %v", pushed)
	}
	set := update["$set"].(bson.M)
	if _, ok := set["mat_files"]; !ok {
		t.Errorf("expected mat_files to be set, got %v", set)
	}
	if _, ok := set["content_files.vn_lat_lon_plot"]; !ok {
		t.Errorf("expected only the lat lon plot key to be set, got %v", set)
	}
}

func TestBuildSessionUpdateAutonomyLog(t *testing.T) {
	// The autonomy log has no converted files, so it shouldn't overwrite the general log's
	run := &models.VehicleRunModel{
		SessionId: "abc123",
		McapFiles: []models.FileModel{{FileName: "12_autonomy.mcap", Stream: "autonomy"}},
	}

	update := buildSessionUpdate(run)

	if _, ok := update["$set"]; ok {
		t.Errorf("expected no $set for a run without converted files, got %v", update["$set"])
	}
	if _, ok := update["$setOnInsert"].(bson.M)["_id"]; ok {
		t.Errorf("expected no _id when the run doesn't have one")
	}
}

// The tests below need a real MongoDB, so they only run when MONGO_TEST_URI is set, for example:
// docker run -d --rm -p 27017:27017 mongo:7 and then MONGO_TEST_URI=mongodb://localhost:27017
func newTestRepository(t *testing.T) *MongoVehicleRunRepository {
	t.Helper()

	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set, skipping mongo test")
	}

	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("could not connect to mongo: %v", err)
	}

	db := client.Database("vehicle_run_test_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() {
		db.Drop(context.Background())
		client.Disconnect(context.Background())
	})

	repo, err := NewMongoVehicleRunRepository(ctx, client, db)
	if err != nil {
		t.Fatalf("could not create repository: %v", err)
	}
	return repo
}

func TestSaveToSessionGroupsLogs(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	early := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	late := early.Add(time.Minute)

	// Autonomy log finishes first, then the general log with the converted files
	autonomy := &models.VehicleRunModel{
		Id:        primitive.NewObjectID(),
		Date:      late,
		SessionId: "abc123",
		McapFiles: []models.FileModel{{FileName: "12_autonomy.mcap", Stream: "autonomy"}},
	}
	general := &models.VehicleRunModel{
		Id:        primitive.NewObjectID(),
		Date:      early,
		SessionId: "abc123",
		McapFiles: []models.FileModel{{FileName: "12_general.mcap", Stream: "general"}},
		MatFiles:  []models.FileModel{{FileName: "12_general.h5"}},
	}

	if _, err := repo.SaveToSession(ctx, autonomy); err != nil {
		t.Fatalf("could not save autonomy log: %v", err)
	}
	saved, err := repo.SaveToSession(ctx, general)
	if err != nil {
		t.Fatalf("could not save general log: %v", err)
	}

	if saved.Id != autonomy.Id {
		t.Errorf("expected the run to keep the first file's id %v, got %v", autonomy.Id, saved.Id)
	}
	if len(saved.McapFiles) != 2 {
		t.Errorf("expected both mcaps on one run, got %v", saved.McapFiles)
	}
	if len(saved.MatFiles) != 1 {
		t.Errorf("expected the general log's converted file, got %v", saved.MatFiles)
	}
	if !saved.Date.Equal(early) {
		t.Errorf("expected the earliest date %v, got %v", early, saved.Date)
	}

	count, err := repo.collection.CountDocuments(ctx, bson.M{"session_id": "abc123"})
	if err != nil || count != 1 {
		t.Errorf("expected 1 run for the session, got %v (err %v)", count, err)
	}
}

func TestSaveToSessionConcurrent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	// Both logs finishing at the same time should still only make one run
	const sessions = 20
	var wg sync.WaitGroup
	errs := make(chan error, sessions*2)
	for i := 0; i < sessions; i++ {
		sessionId := primitive.NewObjectID().Hex()
		for _, stream := range []string{"general", "autonomy"} {
			wg.Add(1)
			go func(stream string) {
				defer wg.Done()
				_, err := repo.SaveToSession(ctx, &models.VehicleRunModel{
					Id:        primitive.NewObjectID(),
					Date:      time.Now(),
					SessionId: sessionId,
					McapFiles: []models.FileModel{{FileName: stream + ".mcap", Stream: stream}},
				})
				errs <- err
			}(stream)
		}
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("save failed: %v", err)
		}
	}

	var runs []models.VehicleRunModel
	cursor, err := repo.collection.Find(ctx, bson.M{})
	if err != nil {
		t.Fatalf("could not list runs: %v", err)
	}
	if err := cursor.All(ctx, &runs); err != nil {
		t.Fatalf("could not decode runs: %v", err)
	}
	if len(runs) != sessions {
		t.Fatalf("expected %d runs, got %d", sessions, len(runs))
	}
	for _, run := range runs {
		if len(run.McapFiles) != 2 {
			t.Errorf("session %v has %d mcaps, expected 2", run.SessionId, len(run.McapFiles))
		}
	}
}

func TestSaveToSessionRequiresSessionId(t *testing.T) {
	repo := &MongoVehicleRunRepository{}
	if _, err := repo.SaveToSession(context.Background(), &models.VehicleRunModel{}); err == nil {
		t.Fatalf("expected an error for a run without a session id")
	}
}

package repository

import (
	"context"
	"fmt"

	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const VehicleRunCollection string = "vehicle_run"

var vehicleRunSort = bson.D{{Key: "date", Value: -1}, {Key: "_id", Value: -1}}

type VehicleRunRepository interface {
	Save(ctx context.Context, vehicleRun *models.VehicleRunModel) (*models.VehicleRunModel, error)
	GetWithVehicleFilters(ctx context.Context, filters *bson.M) ([]models.VehicleRunModel, error)
	GetVehicleRunPage(ctx context.Context, filters *bson.M, page models.PageRequest) ([]models.VehicleRunModel, error)
	GetVehicleRunFromId(ctx context.Context, id primitive.ObjectID) (*models.VehicleRunModel, error)
	DeleteVehicleRunFromId(ctx context.Context, id primitive.ObjectID) error
	UpdateVehicleRunFromId(ctx context.Context, id primitive.ObjectID, vehicleRun *models.VehicleRunModel) error
	SaveToSession(ctx context.Context, vehicleRun *models.VehicleRunModel) (*models.VehicleRunModel, error)
}

type MongoVehicleRunRepository struct {
	dbClient   *mongo.Client
	db         *mongo.Database
	collection *mongo.Collection
}

func NewMongoVehicleRunRepository(ctx context.Context, dbClient *mongo.Client, database *mongo.Database) (*MongoVehicleRunRepository, error) {
	collection := database.Collection(VehicleRunCollection)
	if collection == nil {
		return nil, fmt.Errorf("could not get collection %s", VehicleRunCollection)
	}

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: vehicleRunSort,
	})
	if err != nil {
		return nil, fmt.Errorf("could not create index on %s date and _id: %w", VehicleRunCollection, err)
	}

	// Only one run can exist per session. The partial filter skips runs without a session ID,
	// which is every run uploaded before logs were split.
	_, err = collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "session_id", Value: 1}},
		Options: options.Index().
			SetUnique(true).
			SetPartialFilterExpression(bson.M{"session_id": bson.M{"$exists": true}}),
	})
	if err != nil {
		return nil, fmt.Errorf("could not create index on %s session_id: %w", VehicleRunCollection, err)
	}

	return &MongoVehicleRunRepository{
		dbClient:   dbClient,
		db:         database,
		collection: collection,
	}, nil
}

// Inserts a VehicleRunModel into the MongoDB database
func (repo *MongoVehicleRunRepository) Save(ctx context.Context, vehicleRun *models.VehicleRunModel) (*models.VehicleRunModel, error) {
	res, err := repo.collection.InsertOne(ctx, vehicleRun)
	if err != nil {
		return nil, fmt.Errorf("could not insert vehicle run data: %v, received error: %v", vehicleRun, err)
	}

	vehicleRun.Id = res.InsertedID.(primitive.ObjectID)
	return vehicleRun, nil
}

// Get a VehicleRunModel from the MongoDB database with filters
func (repo *MongoVehicleRunRepository) GetWithVehicleFilters(ctx context.Context, filters *bson.M) ([]models.VehicleRunModel, error) {
	cursor, err := repo.collection.Find(ctx, filters, options.Find().SetSort(vehicleRunSort))
	if err != nil {
		return nil, fmt.Errorf("could not find in vehicle run data with filters %v, received error: %v", filters, err)
	}

	var modelResults []models.VehicleRunModel

	if err = cursor.All(ctx, &modelResults); err != nil {
		return nil, err
	}

	if modelResults == nil {
		modelResults = make([]models.VehicleRunModel, 0)
	}

	return modelResults, nil
}

// GetVehicleRunPage returns at most page.Limit()+1 rows so the caller can tell
// whether another page exists.
func (repo *MongoVehicleRunRepository) GetVehicleRunPage(ctx context.Context, filters *bson.M, page models.PageRequest) ([]models.VehicleRunModel, error) {
	if page.Limit() == 0 {
		return nil, fmt.Errorf("page request must set a limit")
	}

	query := bson.M{}
	if filters != nil {
		for key, value := range *filters {
			query[key] = value
		}
	}

	if after := page.After(); after != nil {
		query = bson.M{"$and": bson.A{
			query,
			bson.M{"$or": bson.A{
				bson.M{"date": bson.M{"$lt": after.Date}},
				bson.M{"date": after.Date, "_id": bson.M{"$lt": after.ID}},
			}},
		}}
	}

	cursor, err := repo.collection.Find(ctx, query,
		options.Find().SetSort(vehicleRunSort).SetLimit(int64(page.Limit()+1)))
	if err != nil {
		return nil, fmt.Errorf("could not find vehicle run page with filters %v, received error: %v", filters, err)
	}

	var modelResults []models.VehicleRunModel
	if err = cursor.All(ctx, &modelResults); err != nil {
		return nil, err
	}

	if modelResults == nil {
		modelResults = make([]models.VehicleRunModel, 0)
	}

	return modelResults, nil
}

// Get a VehicleRunModel from the MongoDB database from a VehicleRun ID
func (repo *MongoVehicleRunRepository) GetVehicleRunFromId(ctx context.Context, id primitive.ObjectID) (*models.VehicleRunModel, error) {
	filter := bson.M{"_id": id}
	result := repo.collection.FindOne(ctx, filter)
	if result.Err() != nil {
		return nil, result.Err()
	}

	var model models.VehicleRunModel
	err := result.Decode(&model)
	if err != nil {
		return nil, fmt.Errorf("could not decode result into model: %v", err)
	}

	return &model, nil
}

// Delete a VehicleRunModel from the MongoDB database from a VehicleRun ID
func (repo *MongoVehicleRunRepository) DeleteVehicleRunFromId(ctx context.Context, id primitive.ObjectID) error {
	filter := bson.M{"_id": id}
	_, err := repo.collection.DeleteOne(ctx, filter)
	if err != nil {
		return err
	}

	return nil
}

// Updates a VehicleRunModel from the MongoDB database from a VehicleRun ID and given vehicleRun
func (repo *MongoVehicleRunRepository) UpdateVehicleRunFromId(ctx context.Context, id primitive.ObjectID, vehicleRun *models.VehicleRunModel) error {
	filter := bson.M{"_id": id}
	resp := repo.collection.FindOneAndReplace(ctx, filter, vehicleRun)
	if resp.Err() != nil {
		return resp.Err()
	}
	return nil
}

// SaveToSession adds the run's files to the run that has the same session ID, or creates that run
// if this is the first file from the session to finish. It's done as one atomic upsert so the
// general and autonomy logs can be processed at the same time without ending up as two runs.
func (repo *MongoVehicleRunRepository) SaveToSession(ctx context.Context, vehicleRun *models.VehicleRunModel) (*models.VehicleRunModel, error) {
	if vehicleRun.SessionId == "" {
		return nil, fmt.Errorf("vehicle run has no session id")
	}

	filter := bson.M{"session_id": vehicleRun.SessionId}
	update := buildSessionUpdate(vehicleRun)
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)

	var saved models.VehicleRunModel
	err := repo.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&saved)

	// If both files from a session try to create the run at the same time, the unique index
	// rejects one of them. Retrying turns that one into an update of the run the other created.
	if mongo.IsDuplicateKeyError(err) {
		err = repo.collection.FindOneAndUpdate(ctx, filter, update, opts).Decode(&saved)
	}
	if err != nil {
		return nil, fmt.Errorf("could not save vehicle run for session %v: %w", vehicleRun.SessionId, err)
	}

	return &saved, nil
}

// buildSessionUpdate builds the upsert that merges a run into its session's run. The MCAPs are
// appended, the converted files are set (only the general log has them), and the run keeps the
// earliest date out of all its files.
func buildSessionUpdate(vehicleRun *models.VehicleRunModel) bson.M {
	setOnInsert := bson.M{
		"car_model": vehicleRun.CarModel,
		"hidden":    vehicleRun.Hidden,
	}
	if !vehicleRun.Id.IsZero() {
		setOnInsert["_id"] = vehicleRun.Id
	}

	update := bson.M{
		"$setOnInsert": setOnInsert,
		"$min":         bson.M{"date": vehicleRun.Date},
	}
	if len(vehicleRun.McapFiles) > 0 {
		update["$push"] = bson.M{"mcap_files": bson.M{"$each": vehicleRun.McapFiles}}
	}

	set := bson.M{}
	if len(vehicleRun.MatFiles) > 0 {
		set["mat_files"] = vehicleRun.MatFiles
	}
	for key, files := range vehicleRun.ContentFiles {
		set["content_files."+key] = files
	}
	if len(set) > 0 {
		update["$set"] = set
	}

	return update
}

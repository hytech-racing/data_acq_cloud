package repository

import (
	"context"
	"fmt"

	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const foxgloveConfigCollection = "foxglove_configs"

type FoxgloveConfigRepository interface {
	GetAllFoxgloveConfigs(ctx context.Context) ([]models.FoxgloveConfigModel, error)
	SaveFoxgloveConfig(ctx context.Context, config models.FoxgloveConfigModel) (models.FoxgloveConfigModel, error)
	GetFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID) (*models.FoxgloveConfigModel, error)
	DeleteFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID) error
	UpdateFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID, config models.FoxgloveConfigModel) error
}

type MongoFoxgloveConfigRepository struct {
	collection *mongo.Collection
}

func NewMongoFoxgloveConfigRepository(database *mongo.Database) *MongoFoxgloveConfigRepository {
	return &MongoFoxgloveConfigRepository{
		collection: database.Collection(foxgloveConfigCollection),
	}
}

func (repo *MongoFoxgloveConfigRepository) SaveFoxgloveConfig(ctx context.Context, config models.FoxgloveConfigModel) (models.FoxgloveConfigModel, error) {
	res, err := repo.collection.InsertOne(ctx, config)
	if err != nil {
		return models.FoxgloveConfigModel{}, fmt.Errorf("could not insert foxglove config: %v", err)
	}

	config.Id = res.InsertedID.(primitive.ObjectID)
	return config, nil
}

func (repo *MongoFoxgloveConfigRepository) GetFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID) (*models.FoxgloveConfigModel, error) {
	result := repo.collection.FindOne(ctx, bson.M{"_id": id})
	if result.Err() != nil {
		return nil, result.Err()
	}

	var model models.FoxgloveConfigModel
	if err := result.Decode(&model); err != nil {
		return nil, fmt.Errorf("could not decode result into model: %v", err)
	}

	return &model, nil
}

func (repo *MongoFoxgloveConfigRepository) GetAllFoxgloveConfigs(ctx context.Context) ([]models.FoxgloveConfigModel, error) {
	cursor, err := repo.collection.Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}

	var configs []models.FoxgloveConfigModel
	if err = cursor.All(ctx, &configs); err != nil {
		return nil, err
	}

	return configs, nil
}

func (repo *MongoFoxgloveConfigRepository) DeleteFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID) error {
	_, err := repo.collection.DeleteOne(ctx, bson.M{"_id": id})
	return err
}

func (repo *MongoFoxgloveConfigRepository) UpdateFoxgloveConfigFromID(ctx context.Context, id primitive.ObjectID, config models.FoxgloveConfigModel) error {
	filter := bson.M{"_id": id}
	resp := repo.collection.FindOneAndReplace(ctx, filter, config)
	if resp.Err() != nil {
		return resp.Err()
	}
	return nil
}
package models

import (
	"context"

	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type FoxgloveConfigModel struct {
	Id          primitive.ObjectID `bson:"_id,omitempty"`
	Description string             `bson:"description,omitempty"`
	File        FileModel          `bson:"file,omitempty"`
}

type FoxgloveConfigModelResponse struct {
	Id          string            `json:"_id"`
	Description string            `json:"description"`
	File        FileModelResponse `json:"file"`
}

func FoxgloveConfigSerialize(ctx context.Context, s3Repo *s3.S3Repository, model FoxgloveConfigModel) FoxgloveConfigModelResponse {
	return FoxgloveConfigModelResponse{
		Id:          model.Id.Hex(),
		Description: model.Description,
		File:        getFileResponse(ctx, s3Repo, model.File),
	}
}

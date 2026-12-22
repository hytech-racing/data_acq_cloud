package models

import (
	"context"
	"time"

	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type VehicleRunModel struct {
	Id             primitive.ObjectID     `bson:"_id,omitempty"`
	ContentFiles   map[string][]FileModel `bson:"content_files,omitempty"`
	SchemaVersions map[string]string      `bson:"schema_versions"`
	Notes          *string                `bson:"notes,omitempty"`
	Location       *string                `bson:"location,omitempty"`
	EventType      *string                `bson:"event_type,omitempty"`
	DynamicFields  map[string]interface{} `bson:"dynamic_fields,omitempty"`
	McapFiles      []FileModel            `bson:"mcap_files,omitempty"`
	CarModel       string                 `bson:"car_model,omitempty"`
	Date           time.Time              `bson:"date"`
	MatFiles       []FileModel            `bson:"mat_files,omitempty"`
	Hidden         bool                   `bson:"hidden,omitempty"`
}

type VehicleRunModelResponse struct {
	Id             string                         `json:"id"`
	Date           time.Time                      `json:"date"`
	CarModel       string                         `json:"car_model"`
	SchemaVersions map[string]string              `json:"schema_versions"`
	Notes          *string                        `json:"notes"`
	McapFiles      []FileModelResponse            `json:"mcap_files"`
	MatFiles       []FileModelResponse            `json:"mat_files"`
	ContentFiles   map[string][]FileModelResponse `json:"content_files"`
	Location       *string                        `json:"location"`
	EventType      *string                        `json:"event_type"`
	DynamicFields  map[string]interface{}         `json:"dynamic_fields"`
	Hidden         bool                           `json:"hidden"`
	McapOnly       bool                           `json:"mcap_only"`
}

func VehicleRunSerialize(ctx context.Context, s3Repo *s3.S3Repository, model VehicleRunModel) VehicleRunModelResponse {
	modelOut := VehicleRunModelResponse{
		Id:             model.Id.Hex(),
		Date:           model.Date,
		CarModel:       model.CarModel,
		SchemaVersions: model.SchemaVersions,
		Notes:          model.Notes,
		Location:       model.Location,
		EventType:      model.EventType,
		DynamicFields:  model.DynamicFields,
		Hidden:         model.Hidden,
	}

	if model.McapFiles != nil && len(model.McapFiles) > 0 {
		fileResponses := getFileResponses(ctx, s3Repo, model.McapFiles)
		modelOut.McapFiles = fileResponses
	}

	// A run is considered mcap-only when no converted .h5 file was attached to it, which is
	// the case when converting the uploaded MCAP into HDF5 failed.
	modelOut.McapOnly = len(model.MatFiles) == 0

	if model.MatFiles != nil && len(model.MatFiles) > 0 {
		fileResponses := getFileResponses(ctx, s3Repo, model.MatFiles)
		modelOut.MatFiles = fileResponses
	}

	modelOut.ContentFiles = make(map[string][]FileModelResponse)
	for key, files := range model.ContentFiles {
		if len(files) > 0 {
			fileResponses := getFileResponses(ctx, s3Repo, files)
			modelOut.ContentFiles[key] = fileResponses
		}
	}

	return modelOut
}


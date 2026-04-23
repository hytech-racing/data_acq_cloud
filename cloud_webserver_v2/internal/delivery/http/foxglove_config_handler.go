package http

import (
	"fmt"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/hytech-racing/cloud-webserver-v2/internal/background"
	"github.com/hytech-racing/cloud-webserver-v2/internal/database"
	hytech_middleware "github.com/hytech-racing/cloud-webserver-v2/internal/middleware"
	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type foxgloveConfigHandler struct {
	s3Repository  *s3.S3Repository
	dbClient      *database.DatabaseClient
	fileProcessor *background.FileProcessor
}

func NewfoxgloveConfigHandler(
	r *chi.Mux,
	s3Repository *s3.S3Repository,
	dbClient *database.DatabaseClient,
	fileProcessor *background.FileProcessor,
	fileUploadMiddleware *hytech_middleware.FileUploadMiddleware,
) {
	handler := &foxgloveConfigHandler{
		s3Repository:  s3Repository,
		dbClient:      dbClient,
		fileProcessor: fileProcessor,
	}

	r.Route("/foxgloveconfigs", func(r chi.Router) {
		// The FileUploadMiddleware is attached to all routes involved with uploading files
		// It limits the amount of uploads we accept to a pre-set limit
		r.With(fileUploadMiddleware.FileUploadSizeLimitMiddleware).Post("/upload", HandlerFunc(handler.UploadFoxgloveConfig).ServeHTTP)
		r.Get("/", handler.GetFoxgloveConfigs)
		r.Get("/{id}", HandlerFunc(handler.GetFoxgloveConfigFromID).ServeHTTP)
		r.Delete("/{id}", HandlerFunc(handler.DeleteFoxgloveConfigFromID).ServeHTTP)
	})
}

func (h *foxgloveConfigHandler) GetFoxgloveConfigs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var resModels []models.FoxgloveConfigModel
	var err error

	resModels, err = h.dbClient.FoxgloveConfigUseCase().GetAllFoxgloveConfigs(ctx)

	if err != nil {
		log.Fatal(err)
	}

	res := make([]models.FoxgloveConfigModelResponse, len(resModels))
	for idx, model := range resModels {
		res[idx] = models.FoxgloveConfigSerialize(ctx, h.s3Repository, model)
	}

	data := make(map[string]interface{})
	data["data"] = res
	data["message"] = make(map[string]interface{})
	render.JSON(w, r, data)
}

func (h *foxgloveConfigHandler) GetFoxgloveConfigFromID(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()

	foxgloveconfigId := chi.URLParam(r, "id")
	if foxgloveconfigId == "" {
		return NewHandlerError("invalid request, must pass in foxgloveconfig id", http.StatusBadRequest)
	}

	objectId, err := primitive.ObjectIDFromHex(foxgloveconfigId)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("could not decode foxgloveconfig id %v, %v", foxgloveconfigId, err), http.StatusInternalServerError)
	}

	foxgloveconfig, err := h.dbClient.VehicleRunUseCase().GetVehicleRunById(ctx, objectId)
	if err != nil {
		if err.Error() == "mongo: no documents in result" {
			return NewHandlerError(fmt.Sprintf("no run with id %v found", foxgloveconfigId), http.StatusNotFound)
		}
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}
	responseFoxgloveConfig := models.VehicleRunSerialize(ctx, h.s3Repository, *foxgloveconfig)
	data := make([]models.VehicleRunModelResponse, 1)
	data[0] = responseFoxgloveConfig

	response := make(map[string]interface{})
	response["message"] = ""
	response["data"] = data

	render.JSON(w, r, response)

	return nil
}

func (h *foxgloveConfigHandler) UploadFoxgloveConfig(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()
	err := r.ParseMultipartForm(32 << 20)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("Failed to parse multipart form"), http.StatusBadRequest)
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		return NewHandlerError(fmt.Sprintf("Could not read file from request"), http.StatusBadRequest)
	}
	defer file.Close()

	s3FileName := fmt.Sprintf("foxgloveConfigs/%s", header.Filename)
	err = h.s3Repository.PutObject(ctx, file, s3FileName)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("Failed to upload to S3: "+err.Error()), http.StatusInternalServerError)
	}

	response := make(map[string]interface{})
	response["message"] = "upload was successful"

	render.JSON(w, r, response)
	return nil
}

func (h *foxgloveConfigHandler) DeleteFoxgloveConfigFromID(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()

	foxgloveconfigId := chi.URLParam(r, "id")
	if foxgloveconfigId == "" {
		return NewHandlerError("invalid request, must pass in foxgloveconfig id", http.StatusBadRequest)
	}

	objectId, err := primitive.ObjectIDFromHex(foxgloveconfigId)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("could not decode mcap id %v, %v", foxgloveconfigId, err), http.StatusInternalServerError)
	}

	foxgloveConfigModel, err := h.dbClient.FoxgloveConfigUseCase().GetFoxgloveConfigFromId(ctx, foxgloveconfigId)
	if err != nil {
		if err.Error() == "mongo: no documents in result" {
			return NewHandlerError(fmt.Sprintf("no foxgloveConfig with id %v found", foxgloveconfigId), http.StatusNotFound)
		}
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}

	err = h.s3Repository.DeleteObject(ctx, foxgloveConfigModel.File.AwsBucket, foxgloveConfigModel.File.FilePath)
	if err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}

	err = h.dbClient.FoxgloveConfigUseCase().DeleteFoxgloveConfigFromId(ctx, objectId)
	if err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}

	return nil
}

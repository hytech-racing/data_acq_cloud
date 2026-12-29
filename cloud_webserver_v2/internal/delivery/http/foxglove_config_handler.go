package http

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/hytech-racing/cloud-webserver-v2/internal/database"
	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"github.com/hytech-racing/cloud-webserver-v2/internal/s3"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type foxgloveConfigHandler struct {
	s3Repository *s3.S3Repository
	dbClient     *database.DatabaseClient
	authHandler  *AuthHandler
}

func NewFoxgloveConfigHandler(
	r *chi.Mux,
	s3Repository *s3.S3Repository,
	dbClient *database.DatabaseClient,
	authHandler *AuthHandler,
) {
	handler := &foxgloveConfigHandler{
		s3Repository: s3Repository,
		dbClient:     dbClient,
		authHandler:  authHandler,
	}

	r.Route("/foxgloveConfigs", func(r chi.Router) {
		r.Get("/", HandlerFunc(handler.GetFoxgloveConfigs).ServeHTTP)
		r.Post("/{id}/description", HandlerFunc(handler.SetFoxgloveConfigDescription).ServeHTTP)
		r.Delete("/{id}", HandlerFunc(handler.DeleteFoxgloveConfigFromID).ServeHTTP)
	})
}

func (h *foxgloveConfigHandler) GetFoxgloveConfigs(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()

	resModels, err := h.dbClient.FoxgloveConfigRepository().GetAllFoxgloveConfigs(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		log.Printf("failed to list foxglove configs: %v", err)
		return NewHandlerError("failed to list foxglove configs", http.StatusInternalServerError)
	}

	res := make([]models.FoxgloveConfigModelResponse, len(resModels))
	for idx, model := range resModels {
		res[idx] = models.FoxgloveConfigSerialize(ctx, h.s3Repository, model)
	}

	response := make(map[string]interface{})
	response["message"] = ""
	response["data"] = res
	render.JSON(w, r, response)
	return nil
}

func (h *foxgloveConfigHandler) SetFoxgloveConfigDescription(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()

	configId := chi.URLParam(r, "id")
	objectId, err := primitive.ObjectIDFromHex(configId)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("could not decode foxgloveconfig id %v, %v", configId, err), http.StatusInternalServerError)
	}

	repo := h.dbClient.FoxgloveConfigRepository()
	config, err := repo.GetFoxgloveConfigFromID(ctx, objectId)
	if err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}
	config.Description = r.URL.Query()["value"][0]
	if err := repo.UpdateFoxgloveConfigFromID(ctx, objectId, *config); err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}

	return nil
}

func (h *foxgloveConfigHandler) DeleteFoxgloveConfigFromID(w http.ResponseWriter, r *http.Request) *HandlerError {
	ctx := r.Context()

	_, logInErr := h.authHandler.CurrentSession(r)
	if logInErr != nil {
		return NewHandlerError("Only logged in users can delete foxglove configs", http.StatusUnauthorized)
	}

	configId := chi.URLParam(r, "id")
	objectId, err := primitive.ObjectIDFromHex(configId)
	if err != nil {
		return NewHandlerError(fmt.Sprintf("could not decode foxgloveconfig id %v, %v", configId, err), http.StatusInternalServerError)
	}

	repo := h.dbClient.FoxgloveConfigRepository()
	config, err := repo.GetFoxgloveConfigFromID(ctx, objectId)
	if err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}
	if err := h.s3Repository.DeleteObject(ctx, config.File.AwsBucket, config.File.FilePath); err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}
	if err := repo.DeleteFoxgloveConfigFromID(ctx, objectId); err != nil {
		return NewHandlerError(err.Error(), http.StatusInternalServerError)
	}
	return nil
}

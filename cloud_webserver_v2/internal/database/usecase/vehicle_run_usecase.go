package usecase

import (
	"context"
	"fmt"

	"github.com/hytech-racing/cloud-webserver-v2/internal/database/repository"
	"github.com/hytech-racing/cloud-webserver-v2/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type VehicleRunUseCase struct {
	vechicleRunRepo repository.VehicleRunRepository
}

func NewVehicleRunUseCase(vehicleRunRepo repository.VehicleRunRepository) *VehicleRunUseCase {
	return &VehicleRunUseCase{
		vechicleRunRepo: vehicleRunRepo,
	}
}

func (uc *VehicleRunUseCase) CreateVehicleRun(ctx context.Context, model *models.VehicleRunModel) (*models.VehicleRunModel, error) {
	model, err := uc.vechicleRunRepo.Save(ctx, model)
	if err != nil {
		return nil, err
	}
	return model, nil
}

// SaveVehicleRunToSession merges the run into the run with the same session ID, creating it if needed
func (uc *VehicleRunUseCase) SaveVehicleRunToSession(ctx context.Context, model *models.VehicleRunModel) (*models.VehicleRunModel, error) {
	return uc.vechicleRunRepo.SaveToSession(ctx, model)
}

func (uc *VehicleRunUseCase) FindVehicleRunByMCAPFileHash(ctx context.Context, fileHash string) ([]models.VehicleRunModel, error) {
	filters := bson.M{
		"mcap_files.file_hash": fileHash,
	}

	fmt.Println(filters)

	result, err := uc.vechicleRunRepo.GetWithVehicleFilters(ctx, &filters)
	if err != nil {
		return nil, err
	}

	return result, nil
}

func buildFilterBSON(filters *models.VehicleRunModelFilters, includeHidden bool) bson.M {
	bson_filters_m := bson.M{}
	bson_or := bson.A{}

	if filters.ID != nil {
		bson_filters_m["id"] = *filters.ID
	}

	if filters.BeforeDate != nil || filters.AfterDate != nil {
		dateFilter := bson.M{}
		if filters.BeforeDate != nil {
			dateFilter["$gte"] = *filters.BeforeDate
		}
		if filters.AfterDate != nil {
			dateFilter["$lte"] = *filters.AfterDate
		}
		bson_filters_m["date"] = dateFilter
	}

	if filters.CarModel != nil {
		bson_filters_m["car_model"] = bson.M{
			"$regex": primitive.Regex{Pattern: *filters.CarModel, Options: "i"},
		}
	}

	if filters.SearchText != nil {
		bson_or = append(bson_or, bson.M{
			"mcap_files.file_name": bson.M{
				"$regex": primitive.Regex{Pattern: *filters.SearchText, Options: "i"},
			},
		})
		bson_or = append(bson_or, bson.M{
			"mat_files.file_name": bson.M{
				"$regex": primitive.Regex{Pattern: *filters.SearchText, Options: "i"},
			},
		})
		bson_or = append(bson_or, bson.M{
			"content_files.file_name": bson.M{
				"$regex": primitive.Regex{Pattern: *filters.SearchText, Options: "i"},
			},
		})
		bson_or = append(bson_or, bson.M{
			"notes": bson.M{
				"$regex": primitive.Regex{Pattern: *filters.SearchText, Options: "i"},
			},
		})
	}

	if filters.Location != nil {
		bson_filters_m["location"] = bson.M{"$regex": primitive.Regex{Pattern: *filters.Location, Options: "i"}}
	}

	if filters.EventType != nil {
		bson_filters_m["event_type"] = bson.M{"$regex": primitive.Regex{Pattern: *filters.EventType, Options: "i"}}
	}

	if len(bson_or) != 0 {
		bson_filters_m["$or"] = bson_or
	}

	if !includeHidden {
		bson_filters_m["hidden"] = bson.M{"$ne": true}
	}

	return bson_filters_m
}

func (uc *VehicleRunUseCase) GetVehicleRunByFilters(ctx context.Context, filters *models.VehicleRunModelFilters, includeHidden bool) ([]models.VehicleRunModel, error) {
	bson_filters_m := buildFilterBSON(filters, includeHidden)

	result, err := uc.vechicleRunRepo.GetWithVehicleFilters(ctx, &bson_filters_m)
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (uc *VehicleRunUseCase) GetVehicleRunByFiltersPage(ctx context.Context, filters *models.VehicleRunModelFilters, includeHidden bool, page models.PageRequest) ([]models.VehicleRunModel, *models.PageCursor, error) {
	bson_filters_m := buildFilterBSON(filters, includeHidden)

	runs, err := uc.vechicleRunRepo.GetVehicleRunPage(ctx, &bson_filters_m, page)
	if err != nil {
		return []models.VehicleRunModel{}, nil, err
	}

	// MongoDB returns limit+1 if there are more pages
	if len(runs) > page.Limit() {
		runs = runs[:page.Limit()]
		last := runs[len(runs)-1]
		return runs, &models.PageCursor{Date: last.Date, ID: last.Id}, nil
	}
	if runs == nil {
		runs = make([]models.VehicleRunModel, 0)
	}

	return runs, nil, nil
}

func (uc *VehicleRunUseCase) GetVehicleRunById(ctx context.Context, id primitive.ObjectID) (*models.VehicleRunModel, error) {
	return uc.vechicleRunRepo.GetVehicleRunFromId(ctx, id)
}

func (uc *VehicleRunUseCase) DeleteVehicleRunById(ctx context.Context, id primitive.ObjectID) error {
	return uc.vechicleRunRepo.DeleteVehicleRunFromId(ctx, id)
}

func (uc *VehicleRunUseCase) UpdateVehicleRun(ctx context.Context, id primitive.ObjectID, model *models.VehicleRunModel) error {
	return uc.vechicleRunRepo.UpdateVehicleRunFromId(ctx, id, model)
}

func (uc *VehicleRunUseCase) AddMiscFile(ctx context.Context, vehicleRunID primitive.ObjectID, awsBucket string, fileName string, filePath string) (*models.VehicleRunModel, error) {
	vehicleRun, err := uc.vechicleRunRepo.GetVehicleRunFromId(ctx, vehicleRunID)
	if err != nil {
		return nil, err
	}
	miscFile := models.FileModel{
		AwsBucket: awsBucket,
		FilePath:  filePath,
		FileName:  fileName,
	}
	if vehicleRun.ContentFiles["misc_files"] == nil {
		vehicleRun.ContentFiles["misc_files"] = []models.FileModel{}
	}
	vehicleRun.ContentFiles["misc_files"] = append(vehicleRun.ContentFiles["misc_files"], miscFile)
	err = uc.vechicleRunRepo.UpdateVehicleRunFromId(ctx, vehicleRunID, vehicleRun)
	if err != nil {
		return nil, err
	}
	return vehicleRun, nil
}

func (uc *VehicleRunUseCase) FileNameExists(ctx context.Context, vehicleRunID primitive.ObjectID, fileName string) (bool, error) {
	vehicleRun, err := uc.vechicleRunRepo.GetVehicleRunFromId(ctx, vehicleRunID)
	if err != nil {
		return true, err
	}
	if vehicleRun.ContentFiles["misc_files"] != nil {
		for _, f := range vehicleRun.ContentFiles["misc_files"] {
			if f.FileName == fileName {
				return true, nil
			}
		}
	}
	return false, nil
}

package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/pkg/utils"

	"gorm.io/gorm"
)

var (
	ErrFeatureFlagNotFound = apperr.New(apperr.NotFound, "Feature flag not found")
	ErrUnknownFlagUser     = apperr.New(apperr.Invalid, "One or more selected users do not exist")
)

type FeatureFlagServiceInterface interface {
	FetchAllFlags(ctx context.Context) ([]models.FeatureFlag, error)
	IsEnabled(ctx context.Context, key string, userID int64) (bool, error)
	UpdateFlag(ctx context.Context, userID int64, key string, req models.FeatureFlagReq) error
}

type FeatureFlagService struct {
	repo          repositories.FeatureFlagRepositoryInterface
	jobDispatcher jobqueue.Dispatcher
}

func NewFeatureFlagService(
	repo *repositories.FeatureFlagRepository,
	jobDispatcher jobqueue.Dispatcher,
) *FeatureFlagService {
	return &FeatureFlagService{
		repo:          repo,
		jobDispatcher: jobDispatcher,
	}
}

var _ FeatureFlagServiceInterface = (*FeatureFlagService)(nil)

func (s *FeatureFlagService) FetchAllFlags(ctx context.Context) ([]models.FeatureFlag, error) {
	return s.repo.FindAllFlags(ctx, nil)
}

func (s *FeatureFlagService) IsEnabled(ctx context.Context, key string, userID int64) (bool, error) {
	return s.repo.IsEnabled(ctx, nil, key, userID)
}

func (s *FeatureFlagService) UpdateFlag(ctx context.Context, userID int64, key string, req models.FeatureFlagReq) error {
	userIDs := slices.Clone(req.UserIDs)
	slices.Sort(userIDs)
	userIDs = slices.Compact(userIDs)

	existing, err := s.repo.FindFlagByKey(ctx, nil, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrFeatureFlagNotFound
		}
		return err
	}

	users, err := s.repo.FindActiveUsersByIDs(ctx, nil, userIDs)
	if err != nil {
		return err
	}
	if len(users) != len(userIDs) {
		return ErrUnknownFlagUser
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := s.repo.UpdateFlagMode(ctx, tx, key, req.Mode); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.repo.ReplaceFlagUsers(ctx, tx, key, userIDs); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	emails := func(users []models.UserLookup) string {
		out := make([]string, 0, len(users))
		for _, u := range users {
			out = append(out, u.Email)
		}
		return strings.Join(out, ", ")
	}

	changes := utils.InitChanges()
	utils.CompareChanges(string(existing.Mode), string(req.Mode), changes, "mode")
	utils.CompareChanges(emails(existing.Users), emails(users), changes, "users")
	if !changes.HasChanges() {
		return nil
	}

	return s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "feature_flag",
		Description: &key,
		Payload:     changes,
		Causer:      &userID,
	})
}

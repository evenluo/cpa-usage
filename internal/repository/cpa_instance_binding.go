package repository

import (
	"context"
	"errors"
	"fmt"

	"cpa-usage/internal/cpa"
	"cpa-usage/internal/entities"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CPAInstanceBindingStore persists the cpa.InstanceGuard binding in SQLite.
type CPAInstanceBindingStore struct {
	db *gorm.DB
}

func NewCPAInstanceBindingStore(db *gorm.DB) *CPAInstanceBindingStore {
	return &CPAInstanceBindingStore{db: db}
}

func (s *CPAInstanceBindingStore) LoadCPAInstanceBinding(ctx context.Context) (cpa.InstanceBinding, bool, error) {
	if s == nil || s.db == nil {
		return cpa.InstanceBinding{}, false, fmt.Errorf("database is nil")
	}
	var row entities.CPAInstanceBinding
	err := s.db.WithContext(ctx).Where("id = ?", entities.CPAInstanceBindingSingletonID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cpa.InstanceBinding{}, false, nil
	}
	if err != nil {
		return cpa.InstanceBinding{}, false, err
	}
	return cpa.InstanceBinding{ServerID: row.ServerID, BoundAt: row.BoundAt.UTC()}, true, nil
}

func (s *CPAInstanceBindingStore) SaveCPAInstanceBinding(ctx context.Context, binding cpa.InstanceBinding) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("database is nil")
	}
	row := entities.CPAInstanceBinding{ID: entities.CPAInstanceBindingSingletonID, ServerID: binding.ServerID, BoundAt: binding.BoundAt.UTC()}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"server_id", "bound_at"}),
	}).Create(&row).Error
}

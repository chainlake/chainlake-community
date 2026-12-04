package repository

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

type diveRepository struct {
	db *gorm.DB
}

// NewDiveRepository creates the dive repository.
func NewDiveRepository(db *gorm.DB) interfaces.DiveRepository {
	return &diveRepository{db: db}
}

func (r *diveRepository) scoped(ctx context.Context, tenantID uint64) *gorm.DB {
	return r.db.WithContext(ctx).Where("tenant_id = ?", tenantID)
}

func (r *diveRepository) Create(ctx context.Context, dive *types.Dive) error {
	return r.db.WithContext(ctx).Create(dive).Error
}

func (r *diveRepository) GetByID(ctx context.Context, tenantID uint64, id string) (*types.Dive, error) {
	var row types.Dive
	err := r.scoped(ctx, tenantID).Where("id = ?", id).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *diveRepository) ListByTenant(ctx context.Context, tenantID uint64) ([]*types.Dive, error) {
	var rows []*types.Dive
	err := r.scoped(ctx, tenantID).Order("updated_at DESC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *diveRepository) NextVersion(ctx context.Context, tenantID uint64, title string) (int, error) {
	var maxVersion *int
	err := r.scoped(ctx, tenantID).Model(&types.Dive{}).
		Where("title = ?", title).
		Select("MAX(version)").Scan(&maxVersion).Error
	if err != nil {
		return 0, err
	}
	if maxVersion == nil {
		return 1, nil
	}
	return *maxVersion + 1, nil
}

func (r *diveRepository) Delete(ctx context.Context, tenantID uint64, id string) error {
	return r.scoped(ctx, tenantID).Where("id = ?", id).Delete(&types.Dive{}).Error
}

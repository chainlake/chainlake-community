package repository

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"gorm.io/gorm"
)

type dataConnectionRepository struct {
	db *gorm.DB
}

// NewDataConnectionRepository creates the data-connection repository.
func NewDataConnectionRepository(db *gorm.DB) interfaces.DataConnectionRepository {
	return &dataConnectionRepository{db: db}
}

func (r *dataConnectionRepository) scoped(ctx context.Context, tenantID uint64) *gorm.DB {
	return r.db.WithContext(ctx).Where("tenant_id = ?", tenantID)
}

func (r *dataConnectionRepository) Create(ctx context.Context, conn *types.DataConnection) error {
	return r.db.WithContext(ctx).Create(conn).Error
}

func (r *dataConnectionRepository) GetByID(ctx context.Context, tenantID uint64, id string) (*types.DataConnection, error) {
	var conn types.DataConnection
	err := r.scoped(ctx, tenantID).Where("id = ?", id).First(&conn).Error
	if err != nil {
		return nil, err
	}
	return &conn, nil
}

func (r *dataConnectionRepository) ListByTenant(ctx context.Context, tenantID uint64) ([]*types.DataConnection, error) {
	var rows []*types.DataConnection
	err := r.scoped(ctx, tenantID).Order("updated_at DESC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *dataConnectionRepository) Update(ctx context.Context, conn *types.DataConnection) error {
	return r.db.WithContext(ctx).Save(conn).Error
}

func (r *dataConnectionRepository) Delete(ctx context.Context, tenantID uint64, id string) error {
	return r.scoped(ctx, tenantID).Where("id = ?", id).Delete(&types.DataConnection{}).Error
}

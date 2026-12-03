package interfaces

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// DataConnectionRepository is the storage contract for external analytical
// database connections. Every query is tenant-scoped; cross-workspace access
// is never possible through this interface.
type DataConnectionRepository interface {
	Create(ctx context.Context, conn *types.DataConnection) error
	GetByID(ctx context.Context, tenantID uint64, id string) (*types.DataConnection, error)
	ListByTenant(ctx context.Context, tenantID uint64) ([]*types.DataConnection, error)
	Update(ctx context.Context, conn *types.DataConnection) error
	Delete(ctx context.Context, tenantID uint64, id string) error
}

// DataConnectionService is the application contract for data connections.
// Secrets are accepted on write paths and never returned on read paths.
type DataConnectionService interface {
	// List returns safe previews for every connection in the workspace.
	List(ctx context.Context) ([]types.DataConnectionPreview, error)
	// Get returns the safe preview for one connection.
	Get(ctx context.Context, id string) (types.DataConnectionPreview, error)
	// Create stores a connection and verifies it against the live database.
	Create(ctx context.Context, name, dbType string, config map[string]string) (types.DataConnectionPreview, error)
	// Update replaces name/config (config omitted = keep existing secrets).
	Update(ctx context.Context, id, name string, config map[string]string) (types.DataConnectionPreview, error)
	// Delete removes a connection.
	Delete(ctx context.Context, id string) error
	// Test verifies connectivity without persisting anything.
	Test(ctx context.Context, dbType string, config map[string]string) error
	// ConnectorTypes returns the supported engines and their form schemas.
	ConnectorTypes(ctx context.Context) ([]types.ConnectorType, error)
	// Tree returns the database/schema/table explorer tree.
	Tree(ctx context.Context, id, database string) (map[string]any, error)
	// Tables lists tables/views in a database (and schema, where applicable).
	Tables(ctx context.Context, id, database, schema string) ([]map[string]any, error)
	// TablePreview samples rows from one table.
	TablePreview(ctx context.Context, id, database, schema, table string, limit int) (*types.ConnectorTablePreview, error)
	// Execute runs a read-only SQL query and returns capped rows.
	Execute(ctx context.Context, id, sql string, maxRows int) (*types.ConnectorTablePreview, error)
}

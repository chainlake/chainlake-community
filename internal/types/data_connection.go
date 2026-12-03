package types

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Data-connection lifecycle states.
const (
	DataConnectionStatusActive  = "active"
	DataConnectionStatusError   = "error"
	DataConnectionStatusTesting = "testing"
)

// DataConnection is a tenant-scoped pointer to an external analytical
// database (PostgreSQL, ClickHouse, MySQL, ...). It stores no data itself:
// execution always goes through the connector sidecar, which holds no
// credentials either — the app resolves them per request from ConfigJSON.
//
// ConfigJSON is encrypted at rest with SYSTEM_AES_KEY (AES-256-GCM, enc:v1:),
// following the same convention as DataSource.ToJSON. Plain values are never
// returned to clients: list/detail responses carry ConfigPreview (host, port,
// user, database) with secrets stripped.
type DataConnection struct {
	ID         string `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID   uint64 `json:"tenant_id" gorm:"index"`
	Name       string `json:"name"`
	DBType     string `json:"db_type" gorm:"type:varchar(50);index"`
	ConfigJSON JSON   `json:"-" gorm:"type:jsonb"`

	Status       string     `json:"status" gorm:"type:varchar(32);default:'active'"`
	Fingerprint  string     `json:"fingerprint" gorm:"type:varchar(64);default:''"`
	LastTestedAt *time.Time `json:"last_tested_at"`
	LastTestOK   bool       `json:"last_test_ok" gorm:"default:false"`
	ErrorMessage string     `json:"error_message"`

	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName returns the data_connections table name.
func (d *DataConnection) TableName() string {
	return "data_connections"
}

// BeforeCreate assigns an ID before persistence.
func (d *DataConnection) BeforeCreate(_ *gorm.DB) error {
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	if d.Status == "" {
		d.Status = DataConnectionStatusActive
	}
	return nil
}

// DataConnectionPreview is the safe projection returned to clients.
type DataConnectionPreview struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	DBType       string     `json:"db_type"`
	Status       string     `json:"status"`
	LastTestedAt *time.Time `json:"last_tested_at"`
	LastTestOK   bool       `json:"last_test_ok"`
	ErrorMessage string     `json:"error_message,omitempty"`
	// Non-secret connection facts for display (host/port/user/database).
	ConfigPreview map[string]string `json:"config_preview,omitempty"`
	CreatedBy     string            `json:"created_by"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// Preview builds the safe client projection. Secrets (password, tokens,
// private keys) never leave the server.
func (d *DataConnection) Preview(cfg map[string]string) DataConnectionPreview {
	safe := map[string]string{}
	for _, k := range []string{"host", "port", "user", "username", "database", "schema", "path"} {
		if v, ok := cfg[k]; ok && v != "" {
			safe[k] = v
		}
	}
	return DataConnectionPreview{
		ID:            d.ID,
		Name:          d.Name,
		DBType:        d.DBType,
		Status:        d.Status,
		LastTestedAt:  d.LastTestedAt,
		LastTestOK:    d.LastTestOK,
		ErrorMessage:  d.ErrorMessage,
		ConfigPreview: safe,
		CreatedBy:     d.CreatedBy,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

// DataConnectionConfig is the decrypted parameter bag (host/port/user/...).
// Values are strings as collected from the connector type schemas; the
// connector coerces ints/bools server-side.
type DataConnectionConfig map[string]string

// ConnectorTypeParam mirrors the connector /connectors/types schema so the UI
// can render the connection form without knowing any dialect.
type ConnectorTypeParam struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Required    bool     `json:"required"`
	Default     any      `json:"default"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// ConnectorType is one supported database engine.
type ConnectorType struct {
	Name             string               `json:"name"`
	Label            string               `json:"label"`
	Parameters       []ConnectorTypeParam `json:"parameters"`
	SupportsSchemas  bool                 `json:"supports_schemas"`
	SupportsCatalogs bool                 `json:"supports_catalogs"`
}

// ConnectorTablePreview is a sampled table view for the schema browser.
type ConnectorTablePreview struct {
	Columns     []string         `json:"columns"`
	ColumnTypes []string         `json:"column_types"`
	Rows        []map[string]any `json:"rows"`
	RowCount    int              `json:"row_count"`
	Stats       map[string]int64 `json:"stats,omitempty"`
	Truncated   bool             `json:"truncated,omitempty"`
}

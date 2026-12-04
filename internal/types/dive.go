package types

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Dive is a persisted, versioned, interactive dashboard-app built by the
// agent from database queries (P2, MotherDuck-Dive style: snapshot first).
// The executable bundle (self-contained HTML: ECharts + embedded rows +
// filter UI) is stored as a file blob; this row is the workspace-level
// registry entry used for listing, versioning and sharing. Open it from the
// chat artifact card, which renders the bundle in the existing sandboxed
// HTML preview.
type Dive struct {
	ID          string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	TenantID    uint64    `json:"tenant_id" gorm:"index"`
	Title       string    `json:"title"`
	SpecJSON    JSON      `json:"-" gorm:"type:jsonb"`
	ArtifactURL string    `json:"-" gorm:"type:text"`
	Version     int       `json:"version"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

// TableName returns the dives table name.
func (d *Dive) TableName() string {
	return "dives"
}

// BeforeCreate assigns an ID before persistence.
func (d *Dive) BeforeCreate(_ *gorm.DB) error {
	if d.ID == "" {
		d.ID = uuid.New().String()
	}
	if d.Version <= 0 {
		d.Version = 1
	}
	return nil
}

// DiveCard is one query + one chart inside a Dive. Query and Chart mirror
// the render_chart tool input so anything previewed in chat can be saved
// verbatim.
type DiveCard struct {
	Title        string   `json:"title"`
	ConnectionID string   `json:"connection_id"`
	SQL          string   `json:"sql"`
	ChartType    string   `json:"chart_type"`
	XField       string   `json:"x_field"`
	YFields      []string `json:"y_fields"`
}

// DiveSpec is the persisted definition of a Dive.
type DiveSpec struct {
	Title string     `json:"title"`
	Cards []DiveCard `json:"cards"`
}

// DivePreview is the safe projection returned to clients.
type DivePreview struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Version   int       `json:"version"`
	CardCount int       `json:"card_count"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Preview builds the safe client projection.
func (d *Dive) Preview(cardCount int) DivePreview {
	return DivePreview{
		ID:        d.ID,
		Title:     d.Title,
		Version:   d.Version,
		CardCount: cardCount,
		CreatedBy: d.CreatedBy,
		CreatedAt: d.CreatedAt,
		UpdatedAt: d.UpdatedAt,
	}
}

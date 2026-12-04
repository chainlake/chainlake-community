package interfaces

import (
	"context"
	"io"

	"github.com/Tencent/WeKnora/internal/types"
)

// DiveRepository is the storage contract for persisted Dives. Every query
// is tenant-scoped.
type DiveRepository interface {
	Create(ctx context.Context, dive *types.Dive) error
	GetByID(ctx context.Context, tenantID uint64, id string) (*types.Dive, error)
	ListByTenant(ctx context.Context, tenantID uint64) ([]*types.Dive, error)
	// NextVersion returns max(version)+1 for the tenant+title pair, or 1.
	NextVersion(ctx context.Context, tenantID uint64, title string) (int, error)
	Delete(ctx context.Context, tenantID uint64, id string) error
}

// SavedDiveCard is one executed card inside a saved Dive: the query that ran
// plus the chart spec and the snapshot rows the bundle embeds.
type SavedDiveCard struct {
	Title        string           `json:"title"`
	Subtitle     string           `json:"subtitle,omitempty"`
	ConnectionID string           `json:"connection_id"`
	SQL          string           `json:"sql"`
	ChartType    string           `json:"chart_type"`
	XField       string           `json:"x_field"`
	YFields      []string         `json:"y_fields"`
	Columns      []string         `json:"columns"`
	Rows         []map[string]any `json:"rows"`
	Truncated    bool             `json:"truncated"`
}

// SavedDive is the result of persisting a Dive: the registry row plus the
// message artifact the chat attaches so the Dive opens in the viewer.
type SavedDive struct {
	Dive     *types.Dive
	Artifact *types.MessageArtifact
	Cards    []SavedDiveCard
}

// SaveDiveCardInput is one agent-requested card: query now, chart after.
type SaveDiveCardInput struct {
	Title        string
	Subtitle     string
	ConnectionID string
	SQL          string
	ChartType    string
	XField       string
	YFields      []string
	MaxRows      int
}

// DiveService builds Dive bundles (execute → chart → persist → register).
type DiveService interface {
	// SaveDive executes every card query, builds the self-contained HTML
	// bundle, uploads it as a chat artifact and registers the Dive row.
	// sessionID scopes the artifact upload; createdBy is recorded on the row.
	SaveDive(ctx context.Context, title, summary, footer string, cards []SaveDiveCardInput, createdBy string) (*SavedDive, error)
	// List returns safe previews for the workspace.
	List(ctx context.Context) ([]types.DivePreview, error)
	// Get returns one row with its card count.
	Get(ctx context.Context, id string) (types.DivePreview, error)
	// Delete removes a Dive registration (bytes are reclaimed by artifact GC).
	Delete(ctx context.Context, id string) error
	// Bundle streams the stored self-contained HTML for the in-app viewer.
	Bundle(ctx context.Context, id string) (io.ReadCloser, string, error)
}

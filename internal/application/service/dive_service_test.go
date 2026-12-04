package service

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDiveDataConn executes canned query results keyed by SQL.
type fakeDiveDataConn struct {
	interfaces.DataConnectionService
	columns []string
	rows    []map[string]any
	err     error
}

func (f *fakeDiveDataConn) Execute(ctx context.Context, id, sql string, maxRows int) (*types.ConnectorTablePreview, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &types.ConnectorTablePreview{Columns: f.columns, Rows: f.rows, RowCount: len(f.rows)}, nil
}

// fakeDiveRepo is an in-memory DiveRepository.
type fakeDiveRepo struct {
	interfaces.DiveRepository
	rows []*types.Dive
}

func (f *fakeDiveRepo) Create(ctx context.Context, dive *types.Dive) error {
	if dive.ID == "" {
		dive.ID = "dive-test-id"
	}
	f.rows = append(f.rows, dive)
	return nil
}

func (f *fakeDiveRepo) NextVersion(ctx context.Context, tenantID uint64, title string) (int, error) {
	max := 0
	for _, r := range f.rows {
		if r.TenantID == tenantID && r.Title == title && r.Version > max {
			max = r.Version
		}
	}
	return max + 1, nil
}

func (f *fakeDiveRepo) ListByTenant(ctx context.Context, tenantID uint64) ([]*types.Dive, error) {
	return f.rows, nil
}

func (f *fakeDiveRepo) GetByID(ctx context.Context, tenantID uint64, id string) (*types.Dive, error) {
	for _, r := range f.rows {
		if r.ID == id {
			return r, nil
		}
	}
	return nil, nil
}

// fakeDiveFiles captures uploaded bundles.
type fakeDiveFiles struct {
	interfaces.FileService
	saved map[string][]byte
}

func (f *fakeDiveFiles) SaveBytes(ctx context.Context, data []byte, tenantID uint64, fileName string, temp bool) (string, error) {
	if f.saved == nil {
		f.saved = map[string][]byte{}
	}
	f.saved[fileName] = data
	return "test://dives/" + fileName, nil
}

func testDiveService(rows []map[string]any) (*diveService, *fakeDiveFiles) {
	files := &fakeDiveFiles{}
	svc := &diveService{
		repo:     &fakeDiveRepo{},
		dataConn: &fakeDiveDataConn{columns: []string{"region", "revenue"}, rows: rows},
		files:    files,
	}
	return svc, files
}

func diveTestCtx() context.Context {
	return context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
}

func TestBuildDiveBundleSelfContained(t *testing.T) {
	cards := []interfaces.SavedDiveCard{{
		Title: "Revenue", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "bar",
		XField: "region", YFields: []string{"revenue"},
		Columns: []string{"region", "revenue"},
		Rows: []map[string]any{
			{"region": "north", "revenue": 10.0},
			{"region": "south", "revenue": 20.0},
		},
	}}
	html, err := buildDiveBundle("Q1 Review", "Rev up 20%.", "", 2, cards)
	require.NoError(t, err)
	assert.Contains(t, html, "Q1 Review")
	assert.Contains(t, html, "Rev up 20%.")
	assert.Contains(t, html, "dive-grid")
	assert.Contains(t, html, "<table")
	// Two cards share one page in a two-column grid.
	two := append(append([]interfaces.SavedDiveCard{}, cards[0]), interfaces.SavedDiveCard{
		Title: "Revenue 2", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "line",
		XField: "region", YFields: []string{"revenue"},
		Columns:  []string{"region", "revenue"},
		Rows:     []map[string]any{{"region": "north", "revenue": 10.0}},
		Subtitle: "North peaks.",
	})
	html2, err := buildDiveBundle("Q1 Review", "Rev up 20%.", "", 2, two)
	require.NoError(t, err)
	assert.Contains(t, html2, "cols-2")
	assert.Contains(t, html2, "North peaks.")
	assert.Contains(t, html, "echarts.init")
	assert.Contains(t, html, "north")
	// No external references: the bundle must render offline.
	assert.NotContains(t, html, "src=\"http")
	assert.NotContains(t, html, "src='http")
	assert.NotContains(t, html, "href=\"http")
}

func TestBuildDiveBundleRejectsBadMapping(t *testing.T) {
	cards := []interfaces.SavedDiveCard{{
		Title: "Bad", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "radar",
		XField: "region", YFields: []string{"revenue"},
		Columns: []string{"region", "revenue"},
		Rows:    []map[string]any{{"region": "n", "revenue": 1.0}},
	}}
	_, err := buildDiveBundle("T", "", "", 1, cards)
	require.Error(t, err)
	_, err = buildDiveBundle("", "", "", 1, cards[:1])
	require.Error(t, err)
}

func TestSaveDiveEndToEnd(t *testing.T) {
	rows := []map[string]any{
		{"region": "north", "revenue": 10.0},
		{"region": "south", "revenue": 20.0},
	}
	svc, files := testDiveService(rows)
	saved, err := svc.SaveDive(diveTestCtx(), "Q1", "", "", []interfaces.SaveDiveCardInput{{
		Title: "Revenue", ConnectionID: "c1", SQL: "SELECT region, SUM(x) FROM t GROUP BY 1",
		ChartType: "bar", XField: "region", YFields: []string{"revenue"},
	}}, "cooldina")
	require.NoError(t, err)
	require.Equal(t, 1, saved.Dive.Version)
	require.Equal(t, "Q1", saved.Dive.Title)
	require.NotNil(t, saved.Artifact)
	assert.Equal(t, ".html", saved.Artifact.FileType)
	assert.Contains(t, string(files.saved[saved.Artifact.FileName]), "south")
	// Second save bumps the version.
	saved2, err := svc.SaveDive(diveTestCtx(), "Q1", "", "", []interfaces.SaveDiveCardInput{{
		Title: "Revenue", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "bar",
		XField: "region", YFields: []string{"revenue"},
	}}, "cooldina")
	require.NoError(t, err)
	assert.Equal(t, 2, saved2.Dive.Version)
}

func TestSaveDiveRejectsBadInput(t *testing.T) {
	svc, _ := testDiveService(nil)
	_, err := svc.SaveDive(diveTestCtx(), "", "", "", nil, "")
	require.Error(t, err)
	_, err = svc.SaveDive(diveTestCtx(), "T", "", "", nil, "")
	require.Error(t, err)
	_, err = svc.SaveDive(diveTestCtx(), "T", "", "", []interfaces.SaveDiveCardInput{{
		Title: "C", ChartType: "bar", XField: "region", YFields: []string{"revenue"},
	}}, "")
	require.Error(t, err) // missing connection_id
}

func TestSaveDivePropagatesQueryError(t *testing.T) {
	svc := &diveService{
		repo:     &fakeDiveRepo{},
		dataConn: &fakeDiveDataConn{err: assert.AnError},
		files:    &fakeDiveFiles{},
	}
	_, err := svc.SaveDive(diveTestCtx(), "T", "", "", []interfaces.SaveDiveCardInput{{
		Title: "C", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "bar",
		XField: "region", YFields: []string{"revenue"},
	}}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query failed")
}

func TestDiveListAndDelete(t *testing.T) {
	svc, _ := testDiveService([]map[string]any{{"region": "n", "revenue": 1.0}})
	_, err := svc.SaveDive(diveTestCtx(), "Q1", "", "", []interfaces.SaveDiveCardInput{{
		Title: "Revenue", ConnectionID: "c1", SQL: "SELECT 1", ChartType: "bar",
		XField: "region", YFields: []string{"revenue"},
	}}, "")
	require.NoError(t, err)
	items, err := svc.List(diveTestCtx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, 1, items[0].CardCount)
	got, err := svc.Get(diveTestCtx(), items[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "Q1", got.Title)
}

func TestSlugifyTitle(t *testing.T) {
	assert.Equal(t, "q1-review", slugifyTitle("Q1 Review!"))
	assert.Equal(t, "", slugifyTitle("!!!"))
	assert.Equal(t, "a-b", slugifyTitle("a  b"))
}

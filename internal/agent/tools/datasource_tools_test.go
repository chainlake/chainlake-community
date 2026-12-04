package tools

import (
	"context"
	"encoding/json"
	"sort"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDatasourceService stubs the workspace service for tool-level tests.
type fakeDatasourceService struct {
	interfaces.DataConnectionService
	rows []map[string]any
}

func (f *fakeDatasourceService) Execute(ctx context.Context, id, sql string, maxRows int) (*types.ConnectorTablePreview, error) {
	cols := []string{}
	if len(f.rows) > 0 {
		for k := range f.rows[0] {
			cols = append(cols, k)
		}
		sort.Strings(cols)
	}
	types_ := make([]string, len(cols))
	return &types.ConnectorTablePreview{Columns: cols, ColumnTypes: types_, Rows: f.rows, RowCount: len(f.rows)}, nil
}

func TestListDataConnectionsRejectsWithoutTenant(t *testing.T) {
	tool := NewListDataConnectionsTool(nil, 0)
	result, err := tool.Execute(context.Background(), json.RawMessage(`{}`))
	require.Error(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Success)
}

func TestDatasourceSchemaRequiresConnectionID(t *testing.T) {
	tool := NewDatasourceSchemaTool(nil, 7)
	result, err := tool.Execute(context.Background(), json.RawMessage(`{}`))
	require.Error(t, err)
	require.NotNil(t, result)
	assert.Contains(t, result.Error, "connection_id")
}

func TestQueryDatasourceValidation(t *testing.T) {
	tool := NewQueryDatasourceTool(nil, 7)
	for _, sql := range []string{"", "DROP TABLE t", "INSERT INTO t VALUES (1)", "DELETE FROM t"} {
		args, _ := json.Marshal(datasourceQueryInput{ConnectionID: "c1", SQL: sql})
		result, err := tool.Execute(context.Background(), args)
		require.Error(t, err, sql)
		require.NotNil(t, result)
		assert.False(t, result.Success)
	}
	args, _ := json.Marshal(datasourceQueryInput{ConnectionID: "", SQL: "SELECT 1"})
	result, err := tool.Execute(context.Background(), args)
	require.Error(t, err)
	assert.Contains(t, result.Error, "connection_id")
}

func TestBuildChartOptionBar(t *testing.T) {
	in := &renderChartInput{
		Title: "Revenue", ChartType: "bar", XField: "region",
		YFields: []string{"revenue"},
		Columns: []string{"region", "revenue"},
		Rows: []map[string]any{
			{"region": "north", "revenue": 10.0},
			{"region": "south", "revenue": "20"},
		},
	}
	option, count, truncated, err := buildChartOption(in)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Equal(t, 2, count)
	assert.Equal(t, "Revenue", option["title"].(map[string]any)["text"])
	series := option["series"].([]any)
	require.Len(t, series, 1)
	assert.Equal(t, "bar", series[0].(map[string]any)["type"])
	assert.Equal(t, []float64{10, 20}, series[0].(map[string]any)["data"])
	xAxis := option["xAxis"].(map[string]any)
	assert.Equal(t, []string{"north", "south"}, xAxis["data"])
}

func TestBuildChartOptionPie(t *testing.T) {
	in := &renderChartInput{
		Title: "Share", ChartType: "pie", XField: "k",
		YFields: []string{"v"},
		Columns: []string{"k", "v"},
		Rows: []map[string]any{
			{"k": "a", "v": 1.0},
			{"k": "b", "v": 2.0},
		},
	}
	option, count, _, err := buildChartOption(in)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	series := option["series"].([]any)
	assert.Equal(t, "pie", series[0].(map[string]any)["type"])
}

func TestBuildChartOptionRejects(t *testing.T) {
	base := func() *renderChartInput {
		return &renderChartInput{
			Title: "T", ChartType: "bar", XField: "a",
			YFields: []string{"b"},
			Columns: []string{"a", "b"},
			Rows:    []map[string]any{{"a": "x", "b": 1.0}},
		}
	}
	cases := map[string]func(*renderChartInput){
		"bad type":      func(in *renderChartInput) { in.ChartType = "radar" },
		"missing title": func(in *renderChartInput) { in.Title = "" },
		"bad x":         func(in *renderChartInput) { in.XField = "zzz" },
		"no y":          func(in *renderChartInput) { in.YFields = nil },
		"bad y":         func(in *renderChartInput) { in.YFields = []string{"zzz"} },
		"empty rows":    func(in *renderChartInput) { in.Rows = nil },
		"pie multi-y": func(in *renderChartInput) {
			in.ChartType = "pie"
			in.YFields = []string{"b", "b"}
		},
		"non-numeric": func(in *renderChartInput) {
			in.Rows = []map[string]any{{"a": "x", "b": "n/a"}}
		},
	}
	for name, mutate := range cases {
		in := base()
		mutate(in)
		_, _, _, err := buildChartOption(in)
		assert.Error(t, err, name)
	}
}

func TestBuildChartOptionTruncates(t *testing.T) {
	rows := make([]map[string]any, 0, maxChartPoints+10)
	for i := 0; i < maxChartPoints+10; i++ {
		rows = append(rows, map[string]any{"a": "x", "b": float64(i)})
	}
	in := &renderChartInput{
		Title: "T", ChartType: "line", XField: "a",
		YFields: []string{"b"}, Columns: []string{"a", "b"}, Rows: rows,
	}
	option, count, truncated, err := buildChartOption(in)
	require.NoError(t, err)
	assert.True(t, truncated)
	assert.Equal(t, maxChartPoints, count)
	series := option["series"].([]any)
	assert.Len(t, series[0].(map[string]any)["data"], maxChartPoints)
}

func TestRenderChartToolEndToEnd(t *testing.T) {
	tool := NewRenderChartTool()
	args, _ := json.Marshal(renderChartInput{
		Title: "T", ChartType: "bar", XField: "a",
		YFields: []string{"b"}, Columns: []string{"a", "b"},
		Rows: []map[string]any{{"a": "x", "b": 1.0}},
	})
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success)
	assert.Equal(t, "data_chart", result.Data["display_type"])
	assert.NotNil(t, result.Data["option"])
}

func TestQueryDatasourceOutputEmbedsRowValues(t *testing.T) {
	// Regression: the model only reads Output text (Data feeds the UI
	// table), so values must appear in text or the model reports empty rows.
	svc := &fakeDatasourceService{rows: []map[string]any{
		{"role": "user", "n": 3},
		{"role": "assistant", "n": 5},
	}}
	tool := NewQueryDatasourceTool(svc, 7)
	args, _ := json.Marshal(datasourceQueryInput{ConnectionID: "c1", SQL: "SELECT role, COUNT(*) AS n FROM t GROUP BY role"})
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success)
	assert.Contains(t, result.Output, `"role":"user"`)
	assert.Contains(t, result.Output, `"n":5`)
	assert.Equal(t, "database_query", result.Data["display_type"])
}

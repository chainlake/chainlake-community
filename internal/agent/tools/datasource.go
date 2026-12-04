package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
)

// Data-connection tools for NL-to-SQL over external databases (P1).
//
// Unlike data_analysis (which reads CSV/Excel documents out of a knowledge
// base), these tools operate on workspace-level data_connections. They carry
// no knowledge-base requirement, so they stay registered for agents with an
// empty KB scope. The tenant is captured at registration time because agent
// turns do not reliably carry TenantIDContextKey into every Execute call.
// Data-connection tool names live in definitions.go alongside every other
// built-in tool; the var blocks below only describe them to the model.

// datasourceTenantContext returns ctx carrying the captured workspace id. 0 means the
// tool was registered without one and must refuse to run instead of querying
// another workspace's connections.
func datasourceTenantContext(ctx context.Context, tenantID uint64) (context.Context, error) {
	if tenantID == 0 {
		return nil, fmt.Errorf("missing workspace context")
	}
	return context.WithValue(ctx, types.TenantIDContextKey, tenantID), nil
}

// maxChartPoints bounds the categories a chart may carry. The model aggregates
// in SQL (GROUP BY) for big tables; this is only a backstop so a forgotten
// GROUP BY cannot blow up the prompt or the renderer.
const maxChartPoints = 100

var listDataConnectionsTool = BaseTool{
	name: ToolListDataConnections,
	description: "List the workspace's external database connections (id, name, engine). " +
		"Call first when the user asks about database data and you do not know which connection to use. " +
		"If there is exactly one connection, use it directly without asking.",
	schema: utils.GenerateSchema[listDataConnectionsInput](),
}

type listDataConnectionsInput struct{}

type ListDataConnectionsTool struct {
	BaseTool
	service  interfaces.DataConnectionService
	tenantID uint64
}

// NewListDataConnectionsTool creates the tool. tenantID is captured from the
// request context by registerTools; 0 means the tool refuses to run.
func NewListDataConnectionsTool(service interfaces.DataConnectionService, tenantID uint64) *ListDataConnectionsTool {
	return &ListDataConnectionsTool{BaseTool: listDataConnectionsTool, service: service, tenantID: tenantID}
}

func (t *ListDataConnectionsTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	ctx, err := datasourceTenantContext(ctx, t.tenantID)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, err
	}
	items, err := t.service.List(ctx)
	if err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to list data connections: %v", err)}, err
	}
	if len(items) == 0 {
		return &types.ToolResult{
			Success: true,
			Output:  "No data connections are configured in this workspace yet. Ask the user to add one from Data Sources before querying database data.",
			Data:    map[string]interface{}{"connections": []interface{}{}},
		}, nil
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%d data connection(s):\n", len(items)))
	simplified := make([]interface{}, 0, len(items))
	for _, c := range items {
		status := "active"
		if c.Status == types.DataConnectionStatusError {
			status = "error"
		}
		fmt.Fprintf(&b, "- %s (engine %s, %s, id %s)\n", c.Name, c.DBType, status, c.ID)
		simplified = append(simplified, map[string]interface{}{
			"id": c.ID, "name": c.Name, "db_type": c.DBType, "status": c.Status,
		})
	}
	return &types.ToolResult{
		Success: true,
		Output:  b.String(),
		Data:    map[string]interface{}{"connections": simplified},
	}, nil
}

var datasourceSchemaTool = BaseTool{
	name: ToolDatasourceSchema,
	description: "Inspect the schema of one external database connection: list tables, " +
		"or describe one table's columns. Always call it before writing SQL against a " +
		"connection whose tables and columns you do not already know. Pass identifiers " +
		"exactly as returned; quote them with double quotes in SQL when needed.",
	schema: utils.GenerateSchema[datasourceSchemaInput](),
}

type datasourceSchemaInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Data connection id from list_data_connections"`
	Database     string `json:"database,omitempty" jsonschema:"Database name when the engine has several (optional)"`
	Schema       string `json:"schema,omitempty" jsonschema:"Schema name for engines with schemas (optional)"`
	Table        string `json:"table,omitempty" jsonschema:"Table name to describe; omit to list tables"`
}

type DatasourceSchemaTool struct {
	BaseTool
	service  interfaces.DataConnectionService
	tenantID uint64
}

// NewDatasourceSchemaTool creates the tool. tenantID is captured from the
// request context by registerTools; 0 means the tool refuses to run.
func NewDatasourceSchemaTool(service interfaces.DataConnectionService, tenantID uint64) *DatasourceSchemaTool {
	return &DatasourceSchemaTool{BaseTool: datasourceSchemaTool, service: service, tenantID: tenantID}
}

func (t *DatasourceSchemaTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input datasourceSchemaInput
	if err := json.Unmarshal(args, &input); err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to parse input args: %v", err)}, err
	}
	if strings.TrimSpace(input.ConnectionID) == "" {
		return &types.ToolResult{Success: false, Error: "connection_id is required (see list_data_connections)"}, fmt.Errorf("missing connection_id")
	}
	ctx, err := datasourceTenantContext(ctx, t.tenantID)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, err
	}
	if strings.TrimSpace(input.Table) == "" {
		tables, err := t.service.Tables(ctx, input.ConnectionID, input.Database, input.Schema)
		if err != nil {
			return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to list tables: %v", err)}, err
		}
		names := make([]string, 0, len(tables))
		for _, tb := range tables {
			name, _ := tb["name"].(string)
			if name == "" {
				continue
			}
			typ, _ := tb["type"].(string)
			if typ != "" {
				names = append(names, fmt.Sprintf("%s (%s)", name, typ))
			} else {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		var b strings.Builder
		fmt.Fprintf(&b, "%d table(s)", len(names))
		if input.Database != "" {
			fmt.Fprintf(&b, " in database %q", input.Database)
		}
		if input.Schema != "" {
			fmt.Fprintf(&b, ", schema %q", input.Schema)
		}
		b.WriteString(":\n")
		for _, n := range names {
			b.WriteString("- " + n + "\n")
		}
		return &types.ToolResult{
			Success: true,
			Output:  b.String(),
			Data:    map[string]interface{}{"tables": tables},
		}, nil
	}
	preview, err := t.service.TablePreview(ctx, input.ConnectionID, input.Database, input.Schema, input.Table, 5)
	if err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to describe table: %v", err)}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Table %s (%d column(s), %d sampled row(s)):\n", input.Table, len(preview.Columns), len(preview.Rows))
	for i, col := range preview.Columns {
		typ := ""
		if i < len(preview.ColumnTypes) {
			typ = preview.ColumnTypes[i]
		}
		fmt.Fprintf(&b, "- %s (%s)\n", col, typ)
	}
	return &types.ToolResult{
		Success: true,
		Output:  b.String(),
		Data: map[string]interface{}{
			"columns":     preview.Columns,
			"columnTypes": preview.ColumnTypes,
		},
	}, nil
}

var queryDatasourceTool = BaseTool{
	name: ToolQueryDatasource,
	description: "Run a read-only SELECT or WITH query on one external database connection. " +
		"Only SELECT/WITH statements are allowed; the query runs with a row cap. " +
		"Call get_datasource_schema first so table and column names are exact, and " +
		"quote identifiers with double quotes when needed. Aggregate in SQL " +
		"(GROUP BY) when the user wants a chart or a summary, and keep exploratory " +
		"queries small with LIMIT.",
	schema: utils.GenerateSchema[datasourceQueryInput](),
}

type datasourceQueryInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Data connection id from list_data_connections"`
	SQL          string `json:"sql" jsonschema:"Read-only SELECT or WITH statement"`
	MaxRows      int    `json:"max_rows,omitempty" jsonschema:"Row cap, 1-1000 (default 100)"`
}

type QueryDatasourceTool struct {
	BaseTool
	service  interfaces.DataConnectionService
	tenantID uint64
}

// NewQueryDatasourceTool creates the tool. tenantID is captured from the
// request context by registerTools; 0 means the tool refuses to run.
func NewQueryDatasourceTool(service interfaces.DataConnectionService, tenantID uint64) *QueryDatasourceTool {
	return &QueryDatasourceTool{BaseTool: queryDatasourceTool, service: service, tenantID: tenantID}
}

func (t *QueryDatasourceTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input datasourceQueryInput
	if err := json.Unmarshal(args, &input); err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to parse input args: %v", err)}, err
	}
	if strings.TrimSpace(input.ConnectionID) == "" {
		return &types.ToolResult{Success: false, Error: "connection_id is required (see list_data_connections)"}, fmt.Errorf("missing connection_id")
	}
	maxRows := input.MaxRows
	if maxRows <= 0 {
		maxRows = 100
	}
	if maxRows > 1000 {
		maxRows = 1000
	}
	upper := strings.ToUpper(strings.TrimSpace(input.SQL))
	if !(strings.HasPrefix(upper, "SELECT") || strings.HasPrefix(upper, "WITH") ||
		strings.HasPrefix(upper, "DESCRIBE") || strings.HasPrefix(upper, "SHOW")) {
		return &types.ToolResult{Success: false, Error: "Only read-only SELECT or WITH queries are allowed"}, fmt.Errorf("non read-only statement rejected")
	}
	ctx, err := datasourceTenantContext(ctx, t.tenantID)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, err
	}
	result, err := t.service.Execute(ctx, input.ConnectionID, input.SQL, maxRows)
	if err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Query execution failed: %v", err)}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Returned %d row(s)", len(result.Rows))
	if result.Truncated {
		b.WriteString(" (truncated to the row cap; aggregate in SQL for full totals)")
	}
	b.WriteString(".\n")
	// The model only sees Output text (Data goes to the UI table), so embed
	// the values here, bounded to keep the prompt small. Point the model at
	// GROUP BY in SQL when it needs full-table totals.
	const maxTextRows = 50
	shown := result.Rows
	textTruncated := false
	if len(shown) > maxTextRows {
		shown = shown[:maxTextRows]
		textTruncated = true
	}
	for i, row := range shown {
		raw, err := json.Marshal(row)
		if err != nil {
			return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to encode row %d: %v", i+1, err)}, err
		}
		fmt.Fprintf(&b, "row %d: %s\n", i+1, raw)
	}
	if textTruncated {
		fmt.Fprintf(&b, "(showing first %d of %d rows in text; the table above shows all %d returned rows)\n", maxTextRows, len(result.Rows), len(result.Rows))
	}
	return &types.ToolResult{
		Success: true,
		Output:  b.String(),
		Data: map[string]interface{}{
			"display_type": ToolDatabaseQuery,
			"columns":      result.Columns,
			"rows":         result.Rows,
			"row_count":    len(result.Rows),
		},
	}, nil
}

var renderChartTool = BaseTool{
	name: ToolRenderChart,
	description: "Render an ECharts chart from query result rows. Pass columns and rows " +
		"verbatim from a query_datasource result — never hand-type the data. " +
		"chart_type is one of bar, line, pie (pie takes exactly one y field). " +
		"x_field is the category/label column, y_fields are numeric columns. " +
		"Aggregate in SQL first (GROUP BY) so the rows are already chart-ready.",
	schema: utils.GenerateSchema[RenderChartInput](),
}

type RenderChartInput struct {
	Title     string           `json:"title" jsonschema:"Chart title"`
	ChartType string           `json:"chart_type" jsonschema:"bar, line or pie"`
	XField    string           `json:"x_field" jsonschema:"Category/label column name"`
	YFields   []string         `json:"y_fields" jsonschema:"Numeric column names (exactly one for pie)"`
	Columns   []string         `json:"columns" jsonschema:"Column names, verbatim from the query result"`
	Rows      []map[string]any `json:"rows" jsonschema:"Result rows, verbatim from the query result"`
}

type RenderChartTool struct {
	BaseTool
}

// NewRenderChartTool creates the tool. It is stateless: the model passes the
// query result rows on every call, so no tenant or storage wiring is needed.
func NewRenderChartTool() *RenderChartTool {
	return &RenderChartTool{BaseTool: renderChartTool}
}

// validChartTypes is the closed set the option builder supports.
var validChartTypes = map[string]bool{"bar": true, "line": true, "pie": true}

func (t *RenderChartTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	_ = ctx
	var input RenderChartInput
	if err := json.Unmarshal(args, &input); err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to parse input args: %v", err)}, err
	}
	option, pointCount, truncated, err := BuildChartOption(&input)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Chart ready: %s with %d point(s)", input.ChartType, pointCount)
	if truncated {
		fmt.Fprintf(&b, " (truncated to %d points; aggregate in SQL for the full picture)", maxChartPoints)
	}
	b.WriteString(". The frontend renders display_type data_chart; describe the chart in your reply.")
	return &types.ToolResult{
		Success: true,
		Output:  b.String(),
		Data: map[string]interface{}{
			"display_type": "data_chart",
			"title":        input.Title,
			"chart_type":   input.ChartType,
			"option":       option,
			"row_count":    pointCount,
			"truncated":    truncated,
		},
	}, nil
}

func chartColumnsSet(columns []string) map[string]bool {
	set := make(map[string]bool, len(columns))
	for _, c := range columns {
		set[c] = true
	}
	return set
}

// CoerceChartNumber turns a decoded JSON cell into a float64. Whole-string
// numbers ("42", "3.5") are accepted because some drivers return decimals as
// text; anything else fails loudly with its location so the model can fix
// the mapping instead of plotting a zero.
func CoerceChartNumber(row int, column string, value any) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, fmt.Errorf("row %d column %q is not numeric: %v", row, column, v.String())
		}
		return f, nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, fmt.Errorf("row %d column %q is empty, expected a number", row, column)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, fmt.Errorf("row %d column %q is not numeric: %q", row, column, v)
		}
		return f, nil
	case nil:
		return 0, fmt.Errorf("row %d column %q is null, expected a number", row, column)
	default:
		return 0, fmt.Errorf("row %d column %q has unsupported value type %T", row, column, value)
	}
}

// BuildChartOption validates the mapping and returns a minimal ECharts v6
// option document. Deterministic by construction: the same rows always
// produce the same spec, which is what makes the chart saveable later.
func BuildChartOption(in *RenderChartInput) (map[string]any, int, bool, error) {
	chartType := strings.ToLower(strings.TrimSpace(in.ChartType))
	if !validChartTypes[chartType] {
		return nil, 0, false, fmt.Errorf("chart_type must be one of bar, line, pie (got %q)", in.ChartType)
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, 0, false, fmt.Errorf("title is required")
	}
	cols := chartColumnsSet(in.Columns)
	if strings.TrimSpace(in.XField) == "" || !cols[in.XField] {
		return nil, 0, false, fmt.Errorf("x_field %q is not in columns %v", in.XField, in.Columns)
	}
	if len(in.YFields) == 0 {
		return nil, 0, false, fmt.Errorf("at least one y field is required")
	}
	for _, y := range in.YFields {
		if !cols[y] {
			return nil, 0, false, fmt.Errorf("y field %q is not in columns %v", y, in.Columns)
		}
	}
	if chartType == "pie" && len(in.YFields) != 1 {
		return nil, 0, false, fmt.Errorf("pie takes exactly one y field (got %d); use bar for comparisons", len(in.YFields))
	}
	if len(in.Rows) == 0 {
		return nil, 0, false, fmt.Errorf("rows is empty: run query_datasource first and pass its rows verbatim")
	}
	rows := in.Rows
	truncated := false
	if len(rows) > maxChartPoints {
		rows = rows[:maxChartPoints]
		truncated = true
	}
	categories := make([]string, 0, len(rows))
	seriesData := make([][]float64, len(in.YFields))
	for i := range seriesData {
		seriesData[i] = make([]float64, 0, len(rows))
	}
	for ri, row := range rows {
		label := ""
		if v, ok := row[in.XField]; ok && v != nil {
			label = fmt.Sprintf("%v", v)
		}
		categories = append(categories, label)
		for si, y := range in.YFields {
			f, err := CoerceChartNumber(ri+1, y, row[y])
			if err != nil {
				return nil, 0, false, err
			}
			seriesData[si] = append(seriesData[si], f)
		}
	}
	option := map[string]any{
		"title":   map[string]any{"text": in.Title},
		"tooltip": map[string]any{"trigger": "axis"},
	}
	if chartType == "pie" {
		items := make([]map[string]any, 0, len(categories))
		for i, name := range categories {
			items = append(items, map[string]any{"name": name, "value": seriesData[0][i]})
		}
		option["tooltip"] = map[string]any{"trigger": "item"}
		option["legend"] = map[string]any{"type": "scroll"}
		option["series"] = []any{
			map[string]any{
				"name":   in.Title,
				"type":   "pie",
				"radius": "55%",
				"data":   items,
			},
		}
		return option, len(categories), truncated, nil
	}
	names := append([]string{}, in.YFields...)
	series := make([]any, 0, len(in.YFields))
	for i, name := range in.YFields {
		series = append(series, map[string]any{
			"name": name,
			"type": chartType,
			"data": seriesData[i],
		})
	}
	option["legend"] = map[string]any{"data": names}
	option["xAxis"] = map[string]any{"type": "category", "data": categories}
	option["yAxis"] = map[string]any{"type": "value"}
	option["series"] = series
	return option, len(categories), truncated, nil
}

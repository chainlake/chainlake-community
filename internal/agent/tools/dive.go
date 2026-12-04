package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
)

var saveDiveTool = BaseTool{
	name: ToolSaveDive,
	description: "Save the current analysis as a Dive: ONE self-contained HTML dashboard " +
		"artifact containing all the charts (grid layout with a KPI summary on top). " +
		"Call after query_datasource returned the numbers; pass one card per chart, " +
		"each with its own connection_id/SQL/chart mapping, plus a summary paragraph " +
		"and a one-line subtitle per card (peak/valley readouts). Every card is " +
		"validated before anything is persisted. Reference the returned file in your " +
		"reply as ![<title>](<file_name>) so the dashboard renders inline; it opens " +
		"full-page from Artifacts and works offline.",
	schema: utils.GenerateSchema[saveDiveInput](),
}

type saveDiveCardInput struct {
	Title        string   `json:"title" jsonschema:"Card title"`
	Subtitle     string   `json:"subtitle,omitempty" jsonschema:"One-line annotation under the title (e.g. peak and valley readouts)"`
	ConnectionID string   `json:"connection_id" jsonschema:"Data connection id from list_data_connections"`
	SQL          string   `json:"sql" jsonschema:"Read-only SELECT used for this card (already verified via query_datasource when possible)"`
	ChartType    string   `json:"chart_type" jsonschema:"bar, line or pie"`
	XField       string   `json:"x_field" jsonschema:"Category/label column name"`
	YFields      []string `json:"y_fields" jsonschema:"Numeric column names (exactly one for pie)"`
}

type saveDiveInput struct {
	Title   string              `json:"title" jsonschema:"Dashboard title"`
	Summary string              `json:"summary,omitempty" jsonschema:"KPI summary paragraph shown at the top of the dashboard"`
	Footer  string              `json:"footer,omitempty" jsonschema:"Footnote line (optional)"`
	Cards   []saveDiveCardInput `json:"cards" jsonschema:"One or more chart cards (pass the same mappings you used for render_chart)"`
}

type SaveDiveTool struct {
	BaseTool
	service  interfaces.DiveService
	tenantID uint64
}

// NewSaveDiveTool creates the tool. tenantID is captured from the request
// context by registerTools; 0 means the tool refuses to run.
func NewSaveDiveTool(service interfaces.DiveService, tenantID uint64) *SaveDiveTool {
	return &SaveDiveTool{BaseTool: saveDiveTool, service: service, tenantID: tenantID}
}

func (t *SaveDiveTool) Execute(ctx context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input saveDiveInput
	if err := json.Unmarshal(args, &input); err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to parse input args: %v", err)}, err
	}
	if strings.TrimSpace(input.Title) == "" {
		return &types.ToolResult{Success: false, Error: "title is required"}, fmt.Errorf("missing title")
	}
	if len(input.Cards) == 0 {
		return &types.ToolResult{Success: false, Error: "at least one card is required"}, fmt.Errorf("no cards")
	}
	ctx, err := datasourceTenantContext(ctx, t.tenantID)
	if err != nil {
		return &types.ToolResult{Success: false, Error: err.Error()}, err
	}
	cards := make([]interfaces.SaveDiveCardInput, 0, len(input.Cards))
	for i, c := range input.Cards {
		if strings.TrimSpace(c.Title) == "" {
			return &types.ToolResult{Success: false, Error: fmt.Sprintf("card %d: title is required", i+1)}, fmt.Errorf("missing card title")
		}
		if strings.TrimSpace(c.ConnectionID) == "" {
			return &types.ToolResult{Success: false, Error: fmt.Sprintf("card %d: connection_id is required", i+1)}, fmt.Errorf("missing connection_id")
		}
		cards = append(cards, interfaces.SaveDiveCardInput{
			Title: c.Title, Subtitle: c.Subtitle, ConnectionID: strings.TrimSpace(c.ConnectionID),
			SQL: c.SQL, ChartType: c.ChartType, XField: c.XField, YFields: c.YFields,
		})
	}
	createdBy, _ := types.UserIDFromContext(ctx)
	saved, err := t.service.SaveDive(ctx, strings.TrimSpace(input.Title), strings.TrimSpace(input.Summary), strings.TrimSpace(input.Footer), cards, createdBy)
	if err != nil {
		return &types.ToolResult{Success: false, Error: fmt.Sprintf("Failed to save dive: %v", err)}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Dive saved: %s (v%d, %d chart(s)). Reference it in your reply as ![%s](%s) so the dashboard card renders.\n",
		saved.Dive.Title, saved.Dive.Version, len(saved.Cards), saved.Dive.Title, saved.Artifact.FileName)
	for i, c := range saved.Cards {
		fmt.Fprintf(&b, "- Card %d %q: %d row(s)%s\n", i+1, c.Title, len(c.Rows), truncatedNote(c.Truncated))
	}
	return &types.ToolResult{
		Success: true,
		Output:  b.String(),
		Data: map[string]interface{}{
			"display_type": "data_dive",
			"dive_id":      saved.Dive.ID,
			"title":        saved.Dive.Title,
			"version":      saved.Dive.Version,
			"file_name":    saved.Artifact.FileName,
			"card_count":   len(saved.Cards),
		},
		Artifacts: types.MessageArtifacts{*saved.Artifact},
	}, nil
}

func truncatedNote(truncated bool) string {
	if truncated {
		return " (truncated to the row cap)"
	}
	return ""
}

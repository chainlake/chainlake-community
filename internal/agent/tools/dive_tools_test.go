package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeDiveService returns a canned SavedDive.
type fakeDiveService struct {
	interfaces.DiveService
	saved *interfaces.SavedDive
	err   error
}

func (f *fakeDiveService) SaveDive(ctx context.Context, title, summary, footer string, cards []interfaces.SaveDiveCardInput, createdBy string) (*interfaces.SavedDive, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.saved, nil
}

func cannedSavedDive() *interfaces.SavedDive {
	return &interfaces.SavedDive{
		Dive:     &types.Dive{ID: "dive1", Title: "Q1", Version: 1},
		Artifact: &types.MessageArtifact{FileName: "dive-q1-v1.html"},
		Cards: []interfaces.SavedDiveCard{{
			Title: "Revenue", Columns: []string{"region", "revenue"},
			Rows: []map[string]any{{"region": "n", "revenue": 1.0}},
		}},
	}
}

func TestSaveDiveToolEndToEnd(t *testing.T) {
	tool := NewSaveDiveTool(&fakeDiveService{saved: cannedSavedDive()}, 7)
	args, _ := json.Marshal(map[string]any{
		"title": "Q1",
		"cards": []any{map[string]any{
			"title": "Revenue", "connection_id": "c1", "sql": "SELECT 1",
			"chart_type": "bar", "x_field": "region", "y_fields": []string{"revenue"},
		}},
	})
	result, err := tool.Execute(context.Background(), args)
	require.NoError(t, err)
	require.True(t, result.Success)
	assert.Equal(t, "data_dive", result.Data["display_type"])
	assert.Equal(t, "dive1", result.Data["dive_id"])
	require.Len(t, result.Artifacts, 1)
	assert.Equal(t, "dive-q1-v1.html", result.Artifacts[0].FileName)
	assert.Contains(t, result.Output, "![Q1](dive-q1-v1.html)")
}

func TestSaveDiveToolValidation(t *testing.T) {
	tool := NewSaveDiveTool(&fakeDiveService{saved: cannedSavedDive()}, 7)
	for name, payload := range map[string]map[string]any{
		"missing title":      {"cards": []any{map[string]any{"title": "C", "connection_id": "c1"}}},
		"no cards":           {"title": "T"},
		"missing connection": {"title": "T", "cards": []any{map[string]any{"title": "C"}}},
	} {
		args, _ := json.Marshal(payload)
		result, err := tool.Execute(context.Background(), args)
		require.Error(t, err, name)
		require.NotNil(t, result)
		assert.False(t, result.Success)
	}
}

func TestSaveDiveToolPropagatesServiceError(t *testing.T) {
	tool := NewSaveDiveTool(&fakeDiveService{err: assert.AnError}, 7)
	args, _ := json.Marshal(map[string]any{
		"title": "T",
		"cards": []any{map[string]any{
			"title": "C", "connection_id": "c1", "sql": "SELECT 1",
			"chart_type": "bar", "x_field": "a", "y_fields": []string{"b"},
		}},
	})
	result, err := tool.Execute(context.Background(), args)
	require.Error(t, err)
	assert.False(t, result.Success)
}

func TestSaveDiveToolRequiresWorkspace(t *testing.T) {
	tool := NewSaveDiveTool(&fakeDiveService{saved: cannedSavedDive()}, 0)
	args, _ := json.Marshal(map[string]any{"title": "T", "cards": []any{map[string]any{"title": "C", "connection_id": "c1"}}})
	_, err := tool.Execute(context.Background(), args)
	require.Error(t, err)
}

package service

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Stored builtin agents predate new tool additions; the rollout folds the
// shipped tools in on read so existing data analysts gain NL-to-SQL and Dive
// dashboards without a manual editor round-trip.
func TestBuiltinToolRolloutAddsDataConnectionTools(t *testing.T) {
	agent := &types.CustomAgent{ID: types.BuiltinDataAnalystID}
	agent.Config.AllowedTools = []string{"data_schema", "data_analysis", "save_chart", "ask_user"}
	applyBuiltinToolRollout(agent)
	for _, name := range []string{
		tools.ToolListDataConnections,
		tools.ToolDatasourceSchema,
		tools.ToolQueryDatasource,
		tools.ToolRenderChart,
		tools.ToolSaveDive,
	} {
		assert.Contains(t, agent.Config.AllowedTools, name)
	}
	// Idempotent: no duplicates on a second read.
	before := len(agent.Config.AllowedTools)
	applyBuiltinToolRollout(agent)
	assert.Len(t, agent.Config.AllowedTools, before)
}

func TestBuiltinToolRolloutSkipsEmptyAllowlist(t *testing.T) {
	agent := &types.CustomAgent{ID: types.BuiltinDataAnalystID}
	agent.Config.AllowedTools = nil
	require.NotPanics(t, func() { applyBuiltinToolRollout(agent) })
	assert.Empty(t, agent.Config.AllowedTools)
}

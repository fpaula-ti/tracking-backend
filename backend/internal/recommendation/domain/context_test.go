package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestBuildSimulationPrefill_matchesModule14Shape(t *testing.T) {
	t.Parallel()
	clientID := uuid.New()
	r1, r2 := uuid.New(), uuid.New()
	prefill := domain.BuildSimulationPrefill(clientID, "merge", []uuid.UUID{r1, r2})
	assert.Equal(t, clientID.String(), prefill["client_id"])
	assert.Equal(t, "merge", prefill["simulation_type"])
	ids, ok := prefill["input_route_ids"].([]string)
	require.True(t, ok)
	assert.Len(t, ids, 2)
}

func TestBuildContext_includesMetricsAndPrefill(t *testing.T) {
	t.Parallel()
	th := domain.DefaultThresholds()
	metrics := map[string]any{"occupancy_pct": 25.0}
	prefill := domain.BuildSimulationPrefill(uuid.New(), "merge", []uuid.UUID{uuid.New()})
	raw := domain.BuildContext(metrics, th, prefill, nil)
	var ctx domain.InsightContext
	require.NoError(t, json.Unmarshal(raw, &ctx))
	assert.Equal(t, 25.0, ctx.Metrics["occupancy_pct"])
	assert.NotNil(t, ctx.SimulationPrefill)
	assert.NotEmpty(t, ctx.ThresholdsUsed)
}

func TestMergeDismissNote(t *testing.T) {
	t.Parallel()
	raw := domain.MergeDismissNote(json.RawMessage(`{"metrics":{}}`), "false positive")
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	assert.Equal(t, "false positive", m["dismiss_note"])
}

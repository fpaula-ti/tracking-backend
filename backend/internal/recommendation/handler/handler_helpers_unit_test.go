package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FlavioVilaca/tracking/internal/recommendation/domain"
)

func TestParseOptionalInsightType(t *testing.T) {
	t.Parallel()
	got, err := parseOptionalInsightType("")
	require.NoError(t, err)
	assert.Nil(t, got)

	valid, err := parseOptionalInsightType("low_occupancy")
	require.NoError(t, err)
	require.NotNil(t, valid)
	assert.Equal(t, domain.InsightLowOccupancy, *valid)

	_, err = parseOptionalInsightType("nope")
	assert.ErrorIs(t, err, domain.ErrInvalidInsightType)
}

func TestParseOptionalSeverity(t *testing.T) {
	t.Parallel()
	got, err := parseOptionalSeverity("")
	require.NoError(t, err)
	assert.Nil(t, got)

	valid, err := parseOptionalSeverity("critical")
	require.NoError(t, err)
	require.NotNil(t, valid)
	assert.Equal(t, domain.SeverityCritical, *valid)

	_, err = parseOptionalSeverity("nope")
	assert.ErrorIs(t, err, domain.ErrInvalidSeverity)
}

func TestParseIncludeDismissed(t *testing.T) {
	t.Parallel()
	assert.False(t, parseIncludeDismissed(httptestNewReq("/?include_dismissed=false")))
	assert.True(t, parseIncludeDismissed(httptestNewReq("/?include_dismissed=true")))
	assert.True(t, parseIncludeDismissed(httptestNewReq("/?include_dismissed=1")))
}

func httptestNewReq(url string) *http.Request {
	return httptest.NewRequest("GET", url, nil)
}

func TestInsightToAttrs_optionalFields(t *testing.T) {
	t.Parallel()
	dismissedBy := uuid.New()
	snoozedBy := uuid.New()
	impact := 3.14
	now := time.Now().UTC()
	dismissedAt := now
	snoozeUntil := now.Add(time.Hour)
	ins := domain.Insight{
		ID: uuid.New(), TenantID: uuid.New(),
		InsightType: domain.InsightGeoOverlap, Severity: domain.SeverityWarning,
		Title: "t", Summary: "s", Context: []byte(`{}`),
		RelatedRouteIDs:      []uuid.UUID{uuid.New()},
		EstimatedImpactScore: &impact,
		DismissedAt:          &dismissedAt,
		DismissedBy:          &dismissedBy,
		SnoozeUntil:          &snoozeUntil,
		SnoozedBy:            &snoozedBy,
		BatchJobID:           "job-1",
		ValidFrom:            now,
		ValidUntil:           now.Add(24 * time.Hour),
		CreatedAt:            now,
	}
	attrs := insightToAttrs(ins)
	assert.Contains(t, attrs, "related_route_ids")
	assert.Contains(t, attrs, "estimated_impact_score")
	assert.Contains(t, attrs, "dismissed_at")
	assert.Contains(t, attrs, "dismissed_by")
	assert.Contains(t, attrs, "snooze_until")
	assert.Contains(t, attrs, "snoozed_by")
	assert.Contains(t, attrs, "batch_job_id")
}

func TestUUIDSliceToStrings(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	out := uuidSliceToStrings([]uuid.UUID{id})
	require.Len(t, out, 1)
	assert.Equal(t, id.String(), out[0])
}

func TestListItemEnvelope(t *testing.T) {
	t.Parallel()
	ins := domain.Insight{
		ID: uuid.New(), TenantID: uuid.New(),
		InsightType: domain.InsightLowOccupancy, Severity: domain.SeverityInfo,
		Title: "t", Summary: "s", Context: []byte(`{}`),
		ValidFrom: time.Now(), ValidUntil: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}
	env := listItemEnvelope(ins)
	assert.Equal(t, recommendationInsightType, env["type"])
}

package infrastructure

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubMatrixFetcher struct {
	matrix map[string][]string
	err    error
}

func (s stubMatrixFetcher) FetchRolePermissionMatrix(ctx context.Context) (map[string][]string, error) {
	return s.matrix, s.err
}

func TestInMemoryPermissionCache_Load_emptySlicesForRolesWithoutPermissions(t *testing.T) {
	ctx := context.Background()
	c := &InMemoryPermissionCache{
		cache: make(map[string][]string),
		fetcher: stubMatrixFetcher{matrix: map[string][]string{
			"role_no_perm": {},
			"role_nil":     nil,
			"role_codes":   {"cost.read", "tenant.read"},
		}},
	}
	require.NoError(t, c.Load(ctx))

	got, err := c.GetPermissions(ctx, "role_no_perm")
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Len(t, got, 0)

	gotNil, err := c.GetPermissions(ctx, "role_nil")
	require.NoError(t, err)
	assert.NotNil(t, gotNil)
	assert.Len(t, gotNil, 0)

	unknown, err := c.GetPermissions(ctx, "not_in_matrix")
	require.NoError(t, err)
	assert.NotNil(t, unknown)
	assert.Len(t, unknown, 0)

	codes, err := c.GetPermissions(ctx, "role_codes")
	require.NoError(t, err)
	assert.Equal(t, []string{"cost.read", "tenant.read"}, codes)
}

func TestInMemoryPermissionCache_Load_propagatesFetcherError(t *testing.T) {
	ctx := context.Background()
	want := errors.New("db down")
	c := &InMemoryPermissionCache{
		cache:   make(map[string][]string),
		fetcher: stubMatrixFetcher{err: want},
	}
	err := c.Load(ctx)
	require.ErrorIs(t, err, want)
}

func TestInMemoryPermissionCache_Reload_callsLoadAgain(t *testing.T) {
	ctx := context.Background()
	f := &stubMatrixFetcherMutable{
		matrices: []map[string][]string{
			{"r": {"a"}},
			{"r": {"a", "b"}},
		},
	}
	c := &InMemoryPermissionCache{cache: make(map[string][]string), fetcher: f}
	require.NoError(t, c.Load(ctx))
	first, _ := c.GetPermissions(ctx, "r")
	assert.Equal(t, []string{"a"}, first)

	require.NoError(t, c.Reload(ctx))
	second, _ := c.GetPermissions(ctx, "r")
	assert.Equal(t, []string{"a", "b"}, second)
}

type stubMatrixFetcherMutable struct {
	matrices []map[string][]string
	i        int
}

func (s *stubMatrixFetcherMutable) FetchRolePermissionMatrix(ctx context.Context) (map[string][]string, error) {
	if s.i >= len(s.matrices) {
		return s.matrices[len(s.matrices)-1], nil
	}
	m := s.matrices[s.i]
	s.i++
	return m, nil
}

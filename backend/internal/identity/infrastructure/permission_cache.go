package infrastructure

import (
	"context"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// rolePermissionMatrixFetcher loads all roles and their atomic permission codes from the DB (B2 / RN-02.8).
type rolePermissionMatrixFetcher interface {
	FetchRolePermissionMatrix(ctx context.Context) (map[string][]string, error)
}

// InMemoryPermissionCache loads role→permissions from DB once and serves
// all RBAC checks from memory. Refresh by calling Reload().
type InMemoryPermissionCache struct {
	mu      sync.RWMutex
	cache   map[string][]string // role name → permission codes
	fetcher rolePermissionMatrixFetcher
}

func NewInMemoryPermissionCache(db *pgxpool.Pool) *InMemoryPermissionCache {
	return &InMemoryPermissionCache{
		cache:   make(map[string][]string),
		fetcher: NewPermissionRepository(db),
	}
}

// Load fetches all role→permission mappings from DB and populates the cache.
// Call this once at startup after migrations have run.
func (c *InMemoryPermissionCache) Load(ctx context.Context) error {
	matrix, err := c.fetcher.FetchRolePermissionMatrix(ctx)
	if err != nil {
		return err
	}
	newCache := make(map[string][]string, len(matrix))
	for role, perms := range matrix {
		dst := make([]string, 0)
		if len(perms) > 0 {
			dst = make([]string, len(perms))
			copy(dst, perms)
		}
		newCache[role] = dst
	}

	c.mu.Lock()
	c.cache = newCache
	c.mu.Unlock()
	return nil
}

// Reload replaces the cache from the database (thread-safe full swap after load completes).
func (c *InMemoryPermissionCache) Reload(ctx context.Context) error {
	return c.Load(ctx)
}

// GetPermissions returns the permission codes for the given role.
// Returns an empty slice for unknown roles (not an error).
func (c *InMemoryPermissionCache) GetPermissions(_ context.Context, role string) ([]string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if perms, ok := c.cache[role]; ok {
		return perms, nil
	}
	return []string{}, nil
}

// HasPermission reports whether the role includes the given atomic permission code.
func (c *InMemoryPermissionCache) HasPermission(ctx context.Context, role, permissionCode string) (bool, error) {
	perms, err := c.GetPermissions(ctx, role)
	if err != nil {
		return false, err
	}
	return slices.Contains(perms, permissionCode), nil
}

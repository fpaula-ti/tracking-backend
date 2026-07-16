package infrastructure

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemoryObjectStorage stores PDF bytes in memory (dev/test).
type MemoryObjectStorage struct {
	mu   sync.RWMutex
	data map[string][]byte
}

func NewMemoryObjectStorage() *MemoryObjectStorage {
	return &MemoryObjectStorage{data: map[string][]byte{}}
}

func (s *MemoryObjectStorage) Put(_ context.Context, key string, body []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := append([]byte(nil), body...)
	s.data[key] = cp
	return nil
}

func (s *MemoryObjectStorage) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.data[key]; !ok {
		return "", fmt.Errorf("object not found: %s", key)
	}
	return "memory://" + key, nil
}

package s3

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMemoryStore_PutHeadGet(t *testing.T) {
	m := NewMemoryStore()
	ctx := context.Background()

	etag, err := m.Put(ctx, "a/b.txt", strings.NewReader("hello"), "text/plain")
	require.NoError(t, err)
	require.NotEmpty(t, etag)

	exists, etag2, err := m.Head(ctx, "a/b.txt")
	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, etag, etag2)

	data, err := m.Get(ctx, "a/b.txt")
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))

	exists, _, err = m.Head(ctx, "missing")
	require.NoError(t, err)
	require.False(t, exists)

	data, err = m.Get(ctx, "missing")
	require.NoError(t, err)
	require.Nil(t, data)
}

func TestMemoryStore_Put_readError(t *testing.T) {
	m := NewMemoryStore()
	_, err := m.Put(context.Background(), "k", &failingReader{}, "text/plain")
	require.Error(t, err)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

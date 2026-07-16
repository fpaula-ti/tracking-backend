package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/require"
)

type mockObjectAPI struct {
	objects map[string][]byte
	putErr  error
	headErr error
	getErr  error
}

func (m *mockObjectAPI) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if m.putErr != nil {
		return nil, m.putErr
	}
	data, _ := io.ReadAll(in.Body)
	if m.objects == nil {
		m.objects = make(map[string][]byte)
	}
	m.objects[*in.Key] = data
	etag := `"mock-etag"`
	return &s3.PutObjectOutput{ETag: &etag}, nil
}

func (m *mockObjectAPI) HeadObject(_ context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if m.headErr != nil {
		return nil, m.headErr
	}
	if _, ok := m.objects[*in.Key]; !ok {
		return nil, errors.New("NotFound: key missing")
	}
	etag := `"mock-etag"`
	return &s3.HeadObjectOutput{ETag: &etag}, nil
}

func (m *mockObjectAPI) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	data, ok := m.objects[*in.Key]
	if !ok {
		return nil, errors.New("NoSuchKey")
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(data))}, nil
}

func TestNewClient_EmptyBucket(t *testing.T) {
	_, err := NewClient(context.Background(), Options{Bucket: "  "})
	require.Error(t, err)
}

func TestNewClient_DefaultRegion(t *testing.T) {
	c, err := NewClient(context.Background(), Options{Bucket: "b", Region: ""})
	require.NoError(t, err)
	require.NotNil(t, c)
}

func TestClient_PutHeadGet_roundTrip(t *testing.T) {
	mock := &mockObjectAPI{objects: make(map[string][]byte)}
	c := &Client{bucket: "test", api: mock}

	etag, err := c.Put(context.Background(), "k1", strings.NewReader("payload"), "text/plain")
	require.NoError(t, err)
	require.Equal(t, "mock-etag", etag)

	exists, headETag, err := c.Head(context.Background(), "k1")
	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, "mock-etag", headETag)

	data, err := c.Get(context.Background(), "k1")
	require.NoError(t, err)
	require.Equal(t, "payload", string(data))
}

func TestClient_Head_notFoundVariants(t *testing.T) {
	c := &Client{bucket: "test", api: &mockObjectAPI{objects: map[string][]byte{}}}

	exists, _, err := c.Head(context.Background(), "missing")
	require.NoError(t, err)
	require.False(t, exists)

	require.True(t, isNotFound(errors.New("NotFound")))
	require.True(t, isNotFound(errors.New("NoSuchKey")))
	require.False(t, isNotFound(errors.New("timeout")))
}

func TestClient_Head_serverError(t *testing.T) {
	c := &Client{bucket: "test", api: &mockObjectAPI{headErr: errors.New("500 internal")}}
	_, _, err := c.Head(context.Background(), "k")
	require.Error(t, err)
}

func TestClient_Put_errors(t *testing.T) {
	var nilClient *Client
	_, err := nilClient.Put(context.Background(), "k", strings.NewReader("x"), "text/plain")
	require.Error(t, err)

	c := &Client{bucket: "b", api: &mockObjectAPI{putErr: errors.New("put failed")}}
	_, err = c.Put(context.Background(), "k", strings.NewReader("x"), "text/plain")
	require.Error(t, err)
}

func TestClient_Get_errors(t *testing.T) {
	var nilClient *Client
	_, err := nilClient.Get(context.Background(), "k")
	require.Error(t, err)

	c := &Client{bucket: "b", api: &mockObjectAPI{getErr: errors.New("get failed")}}
	_, err = c.Get(context.Background(), "k")
	require.Error(t, err)

	c2 := &Client{bucket: "b", api: &mockObjectAPI{objects: map[string][]byte{}}}
	_, err = c2.Get(context.Background(), "missing")
	require.Error(t, err)

	c3 := &Client{bucket: "b", api: &readFailAPI{}}
	_, err = c3.Get(context.Background(), "k")
	require.Error(t, err)
	require.Contains(t, err.Error(), "read s3 object body")
}

func TestClient_Head_status404String(t *testing.T) {
	c := &Client{bucket: "test", api: &mockObjectAPI{headErr: errors.New("status code: 404")}}
	exists, _, err := c.Head(context.Background(), "k")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestClient_Put_nilETag(t *testing.T) {
	mock := &mockObjectAPI{
		objects: make(map[string][]byte),
	}
	// override Put to return nil ETag
	orig := mock.PutObject
	_ = orig
	api := &etagNilAPI{inner: mock}
	c := &Client{bucket: "b", api: api}
	etag, err := c.Put(context.Background(), "k", strings.NewReader("x"), "text/plain")
	require.NoError(t, err)
	require.Empty(t, etag)
}

type etagNilAPI struct{ inner *mockObjectAPI }

func (e *etagNilAPI) PutObject(ctx context.Context, in *s3.PutObjectInput, opt ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if _, err := e.inner.PutObject(ctx, in, opt...); err != nil {
		return nil, err
	}
	return &s3.PutObjectOutput{ETag: nil}, nil
}

func (e *etagNilAPI) HeadObject(ctx context.Context, in *s3.HeadObjectInput, opt ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return e.inner.HeadObject(ctx, in, opt...)
}

func (e *etagNilAPI) GetObject(ctx context.Context, in *s3.GetObjectInput, opt ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return e.inner.GetObject(ctx, in, opt...)
}

type readFailAPI struct{}

func (readFailAPI) PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	return nil, errors.New("not used")
}

func (readFailAPI) HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return nil, errors.New("not used")
}

func (readFailAPI) GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return &s3.GetObjectOutput{Body: io.NopCloser(&errReader{})}, nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

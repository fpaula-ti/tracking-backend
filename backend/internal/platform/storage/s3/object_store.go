package s3

import (
	"context"
	"fmt"
	"io"
	"strings"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// ObjectStore uploads and verifies objects in S3 (or S3-compatible endpoints).
type ObjectStore interface {
	Put(ctx context.Context, key string, body io.Reader, contentType string) (etag string, err error)
	Head(ctx context.Context, key string) (exists bool, etag string, err error)
	Get(ctx context.Context, key string) ([]byte, error)
}

// objectAPI is the S3 subset used by Client (mockable in tests).
type objectAPI interface {
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// Client implements ObjectStore with AWS SDK v2.
type Client struct {
	bucket string
	api    objectAPI
}

// Options configures the S3 client.
type Options struct {
	Region      string
	Bucket      string
	EndpointURL string // optional — LocalStack / MinIO
}

// NewClient builds an ObjectStore from environment-style options.
func NewClient(ctx context.Context, opts Options) (*Client, error) {
	if strings.TrimSpace(opts.Bucket) == "" {
		return nil, fmt.Errorf("s3 bucket is required")
	}
	region := strings.TrimSpace(opts.Region)
	if region == "" {
		region = "us-east-1"
	}

	loadOpts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	s3Opts := []func(*s3.Options){}
	endpoint := strings.TrimSpace(opts.EndpointURL)
	if endpoint != "" {
		s3Opts = append(s3Opts, func(o *s3.Options) {
			o.BaseEndpoint = &endpoint
			o.UsePathStyle = true
		})
	}

	return &Client{
		bucket: opts.Bucket,
		api:    s3.NewFromConfig(cfg, s3Opts...),
	}, nil
}

func (c *Client) Put(ctx context.Context, key string, body io.Reader, contentType string) (string, error) {
	if c == nil || c.api == nil {
		return "", fmt.Errorf("s3 client not configured")
	}
	in := &s3.PutObjectInput{
		Bucket:      &c.bucket,
		Key:         &key,
		Body:        body,
		ContentType: &contentType,
	}
	out, err := c.api.PutObject(ctx, in)
	if err != nil {
		return "", fmt.Errorf("s3 put object %q: %w", key, err)
	}
	if out.ETag == nil {
		return "", nil
	}
	return strings.Trim(*out.ETag, `"`), nil
}

func (c *Client) Head(ctx context.Context, key string) (bool, string, error) {
	if c == nil || c.api == nil {
		return false, "", fmt.Errorf("s3 client not configured")
	}
	out, err := c.api.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: &c.bucket,
		Key:    &key,
	})
	if err != nil {
		if isNotFound(err) {
			return false, "", nil
		}
		if strings.Contains(strings.ToLower(err.Error()), "notfound") ||
			strings.Contains(strings.ToLower(err.Error()), "status code: 404") {
			return false, "", nil
		}
		return false, "", fmt.Errorf("s3 head object %q: %w", key, err)
	}
	etag := ""
	if out.ETag != nil {
		etag = strings.Trim(*out.ETag, `"`)
	}
	return true, etag, nil
}

func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	if c == nil || c.api == nil {
		return nil, fmt.Errorf("s3 client not configured")
	}
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &c.bucket,
		Key:    &key,
	})
	if err != nil {
		return nil, fmt.Errorf("s3 get object %q: %w", key, err)
	}
	defer out.Body.Close()
	data, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, fmt.Errorf("read s3 object body: %w", err)
	}
	return data, nil
}

func isNotFound(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "notfound") ||
		strings.Contains(err.Error(), "NoSuchKey")
}

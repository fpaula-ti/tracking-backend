package domain

import "errors"

var (
	ErrUploadVerifyFailed = errors.New("s3 upload verification failed")
)

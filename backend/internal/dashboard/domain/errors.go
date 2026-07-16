package domain

import "errors"

var ErrInvalidPeriod = errors.New("period_end must be on or after period_start")

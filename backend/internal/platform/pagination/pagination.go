// Package pagination provides shared pagination types and helpers
// used across all list endpoints.
package pagination

import (
	"net/http"
	"strconv"
)

const (
	DefaultPage    = 1
	DefaultPerPage = 25
	MaxPerPage     = 100
)

// Params holds parsed pagination parameters from a query string.
type Params struct {
	Page    int
	PerPage int
}

// Offset returns the SQL OFFSET value for this page.
func (p Params) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// Result wraps a paginated list response.
type Result[T any] struct {
	Data       []T  `json:"data"`
	Pagination Meta `json:"pagination"`
}

// Meta contains pagination metadata returned to clients.
type Meta struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

// NewResult builds a paginated result from a slice and total count.
func NewResult[T any](items []T, total int, p Params) Result[T] {
	totalPages := total / p.PerPage
	if total%p.PerPage != 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}
	return Result[T]{
		Data: items,
		Pagination: Meta{
			Page:       p.Page,
			PerPage:    p.PerPage,
			Total:      total,
			TotalPages: totalPages,
		},
	}
}

// ParseParams reads `page` and `per_page` query parameters from the request.
// Falls back to defaults for missing or invalid values.
func ParseParams(r *http.Request) Params {
	page := queryInt(r, "page", DefaultPage)
	perPage := queryInt(r, "per_page", DefaultPerPage)

	if page < 1 {
		page = DefaultPage
	}
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	if perPage > MaxPerPage {
		perPage = MaxPerPage
	}

	return Params{Page: page, PerPage: perPage}
}

func queryInt(r *http.Request, key string, fallback int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return fallback
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}

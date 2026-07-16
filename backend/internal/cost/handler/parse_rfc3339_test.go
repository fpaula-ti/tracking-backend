package handler

import (
	"testing"
)

func TestParseRFC3339(t *testing.T) {
	t.Parallel()
	ts := "2024-03-15T10:00:00Z"
	got, err := parseRFC3339(ts)
	if err != nil || got.Year() != 2024 {
		t.Fatalf("parse RFC3339: %v %v", got, err)
	}
	got2, err := parseRFC3339("2024-03-15T10:00:00.123456789Z")
	if err != nil {
		t.Fatal(err)
	}
	if got2.Nanosecond() == 0 {
		t.Fatal("expected nano")
	}
	_, err = parseRFC3339("not-a-date")
	if err == nil {
		t.Fatal("expected err")
	}
}

func TestParseRFC3339_empty(t *testing.T) {
	t.Parallel()
	_, err := parseRFC3339("")
	if err == nil {
		t.Fatal("expected err on empty")
	}
}

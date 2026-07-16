package handler

import "testing"

func TestParsePaginationInt(t *testing.T) {
	t.Parallel()
	if parsePaginationInt("abc", 1, 100, 20) != 20 {
		t.Fatal("bad string -> fallback")
	}
	if parsePaginationInt("-5", 1, 100, 20) != 20 {
		t.Fatal("below min -> fallback")
	}
	if parsePaginationInt("200", 1, 100, 20) != 100 {
		t.Fatal("above max -> clamp max")
	}
	if parsePaginationInt("50", 1, 100, 20) != 50 {
		t.Fatal("valid middle")
	}
	if parsePaginationInt("5", 1, 0, 20) != 5 {
		t.Fatal("max zero disables clamp")
	}
}

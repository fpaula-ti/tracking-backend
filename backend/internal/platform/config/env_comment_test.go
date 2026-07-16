package config

import "testing"

func TestTrimTrailingInlineComment(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		{"http://localhost:8000   # empty = use real AWS", "http://localhost:8000"},
		{"http://localhost:4566", "http://localhost:4566"},
		{"  http://x  # y  ", "http://x"},
		{"", ""},
		{"# only comment broken", "# only comment broken"},
	}
	for _, tc := range cases {
		if got := trimTrailingInlineComment(tc.in); got != tc.want {
			t.Fatalf("trimTrailingInlineComment(%q) = %q; want %q", tc.in, got, tc.want)
		}
	}
}

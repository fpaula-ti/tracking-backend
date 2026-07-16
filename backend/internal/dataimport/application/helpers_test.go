package application

import "testing"

func TestDuplicateKey_DigitsOnly(t *testing.T) {
	raw := "ABC-1234"
	got := duplicateKey(&raw)
	if got != "1234" {
		t.Fatalf("expected digits key 1234, got %q", got)
	}
}

func TestImportPassengerDupKey_PrioritizesDocument(t *testing.T) {
	doc := "111.222.333-44"
	emp := "0001"
	got := importPassengerDupKey(&doc, &emp)
	if got != "d:11122233344" {
		t.Fatalf("unexpected dup key: %q", got)
	}
}

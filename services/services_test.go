package services

import (
	"strings"
	"testing"
)

func TestParseDriver(t *testing.T) {
	for _, driver := range []string{"mock", "live"} {
		if got, err := parseDriver(driver); err != nil || got != driver {
			t.Fatalf("%s: got %q, %v", driver, got, err)
		}
	}
	if _, err := parseDriver("x"); err == nil {
		t.Fatal("expected invalid driver error")
	}
}

func TestParseProviders(t *testing.T) {
	got, err := parseProviders("gemini, groq,,")
	if err != nil || strings.Join(got, ",") != "gemini,groq" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := parseProviders("gemini,openia"); err == nil || !strings.Contains(err.Error(), "openia") {
		t.Fatalf("got %v", err)
	}
}

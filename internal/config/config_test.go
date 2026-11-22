package config_test

import (
	"reflect"
	"testing"

	"github.com/muhan-alan-li/falcon/internal/config"
)

func TestParseEmails(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"empty", "", []string{}},
		{"spaces only", "  ,  , ", []string{}},
		{"one", "a@example.com", []string{"a@example.com"}},
		{
			"trims and lowercases",
			" A@Example.com , B@EXAMPLE.com ",
			[]string{"a@example.com", "b@example.com"},
		},
		{
			"drops duplicates",
			"a@example.com,A@example.com,a@example.com",
			[]string{"a@example.com"},
		},
		{
			"drops empty parts",
			"a@example.com,,b@example.com,",
			[]string{"a@example.com", "b@example.com"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := config.ParseEmails(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseEmails(%q) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestLoadReadsAllowedEmails(t *testing.T) {
	t.Setenv("BUDGET_ALLOWED_EMAILS", " A@Example.com , b@example.com ")
	cfg := config.Load()
	want := []string{"a@example.com", "b@example.com"}
	if !reflect.DeepEqual(cfg.AllowedEmails, want) {
		t.Fatalf("AllowedEmails = %#v, want %#v", cfg.AllowedEmails, want)
	}
}

func TestLoadReadsConnectionsEmails(t *testing.T) {
	t.Setenv("BUDGET_CONNECTIONS_EMAILS", " A@Example.com , b@example.com ")
	cfg := config.Load()
	want := []string{"a@example.com", "b@example.com"}
	if !reflect.DeepEqual(cfg.ConnectionsEmails, want) {
		t.Fatalf("ConnectionsEmails = %#v, want %#v", cfg.ConnectionsEmails, want)
	}
}

package securityacceptance

import (
	"context"
	"strings"
	"testing"
)

func TestExternalPostgresRejectsIncompleteContract(t *testing.T) {
	const secret = "synthetic-secret-value"
	cases := []struct {
		name     string
		required string
		rawURL   string
	}{
		{name: "missing requirement", required: "", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=disable"},
		{name: "missing url", required: "1", rawURL: ""},
		{name: "remote host", required: "1", rawURL: "postgres://user:" + secret + "@example.com:5432/freight_test?sslmode=disable"},
		{name: "invalid url", required: "1", rawURL: "not a database url"},
		{name: "tls required", required: "1", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=require"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("REQUIRE_TEST_DATABASE", tc.required)
			t.Setenv("TEST_DATABASE_URL", tc.rawURL)
			_, err := CreateOwnedDatabase(context.Background())
			if err == nil {
				t.Fatal("expected fail-closed rejection")
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "postgres://") {
				t.Fatal("rejection exposed credential material")
			}
		})
	}
}

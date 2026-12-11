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
		cluster  string
		rawURL   string
	}{
		{name: "missing requirement", required: "", cluster: "grant", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=disable"},
		{name: "missing url", required: "1", cluster: "grant", rawURL: ""},
		{name: "remote host", required: "1", cluster: "grant", rawURL: "postgres://user:" + secret + "@example.com:5432/freight_test?sslmode=disable"},
		{name: "invalid url", required: "1", cluster: "grant", rawURL: "not a database url"},
		{name: "tls required", required: "1", cluster: "grant", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=require"},
		{name: "hostaddr override", required: "1", cluster: "grant", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=disable&hostaddr=203.0.113.10"},
		{name: "options override", required: "1", cluster: "grant", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=disable&options=-csearch_path%3Dpublic"},
		{name: "missing cluster", required: "1", cluster: "", rawURL: "postgres://user:" + secret + "@127.0.0.1:5432/freight_test?sslmode=disable"},
		{name: "grant on policy port", required: "1", cluster: "grant", rawURL: "postgres://user:" + secret + "@127.0.0.1:5433/freight_test?sslmode=disable"},
		{name: "policy on grant port", required: "1", cluster: "policy", rawURL: "postgres://user:" + secret + "@localhost:5432/freight_test?sslmode=disable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("REQUIRE_TEST_DATABASE", tc.required)
			t.Setenv("TEST_DATABASE_CLUSTER", tc.cluster)
			t.Setenv("TEST_DATABASE_URL", tc.rawURL)
			_, err := CreateOwnedDatabase(context.Background())
			if err == nil {
				t.Fatal("expected fail-closed rejection")
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "postgres://") || strings.Contains(err.Error(), "203.0.113.10") {
				t.Fatal("rejection exposed credential material")
			}
			lower := strings.ToLower(err.Error())
			if strings.Contains(lower, "connection refused") || strings.Contains(lower, "dial ") || strings.Contains(lower, "i/o timeout") {
				t.Fatal("rejection reached the network")
			}
		})
	}
}

func TestExternalPostgresAssignsIndependentClusters(t *testing.T) {
	const secret = "synthetic-secret-value"
	cases := []struct {
		cluster  string
		rawURL   string
		endpoint string
	}{
		{cluster: "grant", rawURL: "postgres://user:" + secret + "@localhost:5432/freight_test?sslmode=disable", endpoint: "localhost:5432"},
		{cluster: "policy", rawURL: "postgres://user:" + secret + "@localhost:5433/freight_test?sslmode=disable", endpoint: "localhost:5433"},
	}
	for _, tc := range cases {
		t.Run(tc.cluster, func(t *testing.T) {
			t.Setenv("REQUIRE_TEST_DATABASE", "1")
			t.Setenv("TEST_DATABASE_CLUSTER", tc.cluster)
			t.Setenv("TEST_DATABASE_URL", tc.rawURL)
			contract, err := validateAdminConfig(tc.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			if contract.cluster != tc.cluster || contract.endpoint != tc.endpoint {
				t.Fatalf("cluster=%s endpoint=%s", contract.cluster, contract.endpoint)
			}
			if strings.Contains(contract.endpoint, secret) || strings.Contains(contract.endpoint, "postgres://") {
				t.Fatal("endpoint included credential material")
			}
			if contract.cfg.TLSConfig != nil || len(contract.cfg.Fallbacks) != 0 {
				t.Fatal("accepted an overridden connection")
			}
		})
	}
}

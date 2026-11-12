package main

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadConfig(t *testing.T) {
	cfg, err := loadConfig(env(map[string]string{"PUBLIC_URL": "http://localhost:8090"}))
	if err != nil || cfg.PublicURL != "http://localhost:8090" || cfg.Addr != defaultAddr {
		t.Fatalf("unexpected config %+v, %v", cfg, err)
	}
	cfg, err = loadConfig(env(map[string]string{"PUBLIC_URL": "https://login.example", "LISTEN_ADDR": ":9090"}))
	if err != nil || cfg.Addr != ":9090" {
		t.Fatalf("LISTEN_ADDR not applied: %+v, %v", cfg, err)
	}
}

func TestLoadConfigRejectsPublicURL(t *testing.T) {
	for _, bad := range []string{"", "localhost:8090", "ftp://x", "http://localhost:8090/tenant"} {
		if _, err := loadConfig(env(map[string]string{"PUBLIC_URL": bad})); err == nil || !strings.Contains(err.Error(), "PUBLIC_URL") {
			t.Errorf("%q: want an error about PUBLIC_URL, got %v", bad, err)
		}
	}
}

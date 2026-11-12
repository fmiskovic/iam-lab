package main

import (
	"fmt"
	"net/url"
)

const defaultAddr = ":8080"

// config is read from the environment once at startup.
type config struct {
	// PublicURL is the base URL browsers use to reach the stand-in. It is part of the issuer.
	PublicURL string
	Addr      string
}

func loadConfig(getenv func(string) string) (config, error) {
	publicURL, err := requireURL(getenv, "PUBLIC_URL")
	if err != nil {
		return config{}, err
	}
	addr := getenv("LISTEN_ADDR")
	if addr == "" {
		addr = defaultAddr
	}
	return config{PublicURL: publicURL, Addr: addr}, nil
}

func requireURL(getenv func(string) string, key string) (string, error) {
	raw := getenv(key)
	u, err := url.Parse(raw)
	if raw == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		return "", fmt.Errorf("%s must be an absolute http(s) URL without a path, got %q", key, raw)
	}
	return raw, nil
}

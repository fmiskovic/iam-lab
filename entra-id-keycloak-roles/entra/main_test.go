package main

import (
	"net"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthcheck(t *testing.T) {
	server := httptest.NewServer(testServer().routes())
	_, port, err := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	if got := healthcheck(":" + port); got != 0 {
		t.Fatalf("healthy server: want 0, got %d", got)
	}
	if got := healthcheck("not-an-address"); got != 1 {
		t.Fatalf("bad address: want 1, got %d", got)
	}
	server.Close()
	if got := healthcheck(":" + port); got != 1 {
		t.Fatalf("stopped server: want 1, got %d", got)
	}
}

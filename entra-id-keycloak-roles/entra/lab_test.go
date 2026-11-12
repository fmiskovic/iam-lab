package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postJSON(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestLabMembershipAndReset(t *testing.T) {
	srv := testServer()
	h := srv.routes()

	rec := postJSON(t, h, "/_lab/memberships", `{"user":"bob@iamlab.example","group":"Project 199","member":true}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"groups":201`) {
		t.Fatalf("want Bob in 201 groups, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(t, h, "/_lab/reset", ""); rec.Code != http.StatusOK {
		t.Fatalf("reset: want 200, got %d", rec.Code)
	}
	if u, _ := srv.dir.user("bob@iamlab.example"); len(u.GroupIDs) != 200 {
		t.Fatalf("reset must restore 200 groups, got %d", len(u.GroupIDs))
	}
}

func TestLabMembershipRejects(t *testing.T) {
	h := testServer().routes()
	tests := []struct{ body, want string }{
		{`{"user":"bob@iamlab.example","group":"Project 199"}`, "invalid_request"},
		{`{"user":"bob@iamlab.example","group":"Project 199","member":true,"admin":true}`, "invalid_request"},
		{`not json`, "invalid_request"},
		{`{"user":"carol@iamlab.example","group":"Project 199","member":true}`, "unknown user"},
		{`{"user":"bob@iamlab.example","group":"Payroll","member":true}`, "unknown group"},
	}
	for _, tt := range tests {
		rec := postJSON(t, h, "/_lab/memberships", tt.body)
		if rec.Code < 400 || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%s: want an error containing %q, got %d: %s", tt.body, tt.want, rec.Code, rec.Body.String())
		}
	}
}

func TestLabUser(t *testing.T) {
	h := testServer().routes()
	rec := do(t, h, http.MethodGet, "/_lab/users/alice@iamlab.example", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"groups":["All Employees","Inventory Managers"]`) {
		t.Fatalf("want Alice's two group names, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, http.MethodGet, "/_lab/users/carol@iamlab.example", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown user: want 404, got %d", rec.Code)
	}
}

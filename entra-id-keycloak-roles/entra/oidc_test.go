package main

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testPublicURL = "http://localhost:8090"

var testKey = sync.OnceValue(func() signingKey {
	key, err := newSigningKey()
	if err != nil {
		panic(err)
	}
	return key
})

func testServer() *server { return newServer(testPublicURL, newDirectory(), testKey()) }

func do(t *testing.T, h http.Handler, method, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func authorizeURL(params url.Values) string {
	return "/" + tenantID + "/oauth2/v2.0/authorize?" + params.Encode()
}

func codeRequest(clientID, user string) url.Values {
	return url.Values{
		"client_id": {clientID}, "redirect_uri": {brokerEndpoint("groups-import")}, "response_type": {"code"},
		"scope": {"openid profile email"}, "state": {"st-1"}, "nonce": {"n-1"}, "login_hint": {user},
	}
}

// signInCode runs the authorize step and returns the code from the redirect.
func signInCode(t *testing.T, h http.Handler, params url.Values) string {
	t.Helper()
	rec := do(t, h, http.MethodGet, authorizeURL(params), nil)
	if rec.Code != http.StatusFound {
		t.Fatalf("want a redirect, got %d: %s", rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if location.Query().Get("state") != "st-1" {
		t.Fatalf("state not returned: %s", location)
	}
	return location.Query().Get("code")
}

func redeemForm(code string) url.Values {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {brokerEndpoint("groups-import")},
		"client_id": {groupsImportApp}, "client_secret": {"groups-import-secret"},
	}
}

func tokenURL() string { return "/" + tenantID + "/oauth2/v2.0/token" }

// verifyWithJWKS checks the ID token the way Keycloak does: signature from the published
// keys, issuer and audience.
func verifyWithJWKS(t *testing.T, h http.Handler, idToken string) jwt.MapClaims {
	t.Helper()
	var set struct{ Keys []jwk }
	rec := do(t, h, http.MethodGet, "/"+tenantID+"/discovery/v2.0/keys", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("bad JWKS: %s", rec.Body.String())
	}
	n, _ := base64.RawURLEncoding.DecodeString(set.Keys[0].Modulus)
	e, _ := base64.RawURLEncoding.DecodeString(set.Keys[0].Exponent)
	public := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}

	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(idToken, claims, func(token *jwt.Token) (any, error) {
		if token.Header["kid"] != set.Keys[0].KeyID {
			t.Errorf("kid %v not in JWKS", token.Header["kid"])
		}
		return public, nil
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(testPublicURL+"/"+tenantID+"/v2.0"),
		jwt.WithAudience(groupsImportApp), jwt.WithExpirationRequired())
	if err != nil {
		t.Fatalf("ID token doesn't verify: %v", err)
	}
	return claims
}

func TestCodeFlow(t *testing.T) {
	h := testServer().routes()
	code := signInCode(t, h, codeRequest(groupsImportApp, "alice@iamlab.example"))

	rec := do(t, h, http.MethodPost, tokenURL(), redeemForm(code))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("want 200 no-store, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TokenType   string `json:"token_type"`
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.TokenType != "Bearer" || resp.AccessToken == "" {
		t.Fatalf("unexpected token response: %s", rec.Body.String())
	}
	claims := verifyWithJWKS(t, h, resp.IDToken)
	if claims["preferred_username"] != "alice@iamlab.example" || claims["nonce"] != "n-1" {
		t.Fatalf("unexpected claims: %v", claims)
	}

	if again := do(t, h, http.MethodPost, tokenURL(), redeemForm(code)); again.Code != http.StatusBadRequest ||
		!strings.Contains(again.Body.String(), "already used") {
		t.Fatalf("a code must work once, got %d: %s", again.Code, again.Body.String())
	}
}

func TestTokenEndpointAcceptsBasicAuth(t *testing.T) {
	h := testServer().routes()
	form := redeemForm(signInCode(t, h, codeRequest(groupsImportApp, "alice@iamlab.example")))
	form.Del("client_id")
	form.Del("client_secret")
	req := httptest.NewRequest(http.MethodPost, tokenURL(), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(groupsImportApp, "groups-import-secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 with client_secret_basic, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTokenEndpointRejects(t *testing.T) {
	srv := testServer()
	h := srv.routes()
	fresh := func() url.Values {
		return redeemForm(signInCode(t, h, codeRequest(groupsImportApp, "alice@iamlab.example")))
	}

	tests := []struct {
		name       string
		form       func() url.Values
		wantStatus int
		wantError  string
	}{
		{"wrong secret", func() url.Values { f := fresh(); f.Set("client_secret", "guess"); return f }, 401, "invalid_client"},
		{"unknown client", func() url.Values { f := fresh(); f.Set("client_id", "nobody"); return f }, 401, "invalid_client"},
		{"other grant", func() url.Values { f := fresh(); f.Set("grant_type", "password"); return f }, 400, "unsupported_grant_type"},
		{"unknown code", func() url.Values { f := fresh(); f.Set("code", "made-up"); return f }, 400, "unknown or already used code"},
		{"other redirect_uri", func() url.Values {
			f := fresh()
			f.Set("redirect_uri", "http://localhost:8080/elsewhere")
			return f
		}, 400, "redirect_uri does not match"},
		{"code of another client", func() url.Values {
			f := fresh()
			f.Set("client_id", groupsForceApp)
			f.Set("client_secret", "groups-force-secret")
			return f
		}, 400, "issued to another client"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, tokenURL(), tt.form())
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantError) {
				t.Fatalf("want %d %q, got %d: %s", tt.wantStatus, tt.wantError, rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("expired code", func(t *testing.T) {
		form := fresh()
		srv.now = func() time.Time { return time.Now().Add(codeLifetime + time.Second) }
		defer func() { srv.now = time.Now }()
		if rec := do(t, h, http.MethodPost, tokenURL(), form); !strings.Contains(rec.Body.String(), "code expired") {
			t.Fatalf("want code expired, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestAuthorizeRejects(t *testing.T) {
	h := testServer().routes()

	unknownClient := codeRequest("nobody", "alice@iamlab.example")
	if rec := do(t, h, http.MethodGet, authorizeURL(unknownClient), nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown client: want 400 without a redirect, got %d", rec.Code)
	}
	otherRedirect := codeRequest(groupsImportApp, "alice@iamlab.example")
	otherRedirect.Set("redirect_uri", "https://attacker.example/callback")
	if rec := do(t, h, http.MethodGet, authorizeURL(otherRedirect), nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unregistered redirect_uri: want 400 without a redirect, got %d", rec.Code)
	}

	for param, want := range map[string]string{"response_type": "unsupported_response_type", "scope": "invalid_scope"} {
		params := codeRequest(groupsImportApp, "alice@iamlab.example")
		params.Set(param, "token")
		rec := do(t, h, http.MethodGet, authorizeURL(params), nil)
		if rec.Code != http.StatusFound || !strings.Contains(rec.Header().Get("Location"), "error="+want) {
			t.Fatalf("%s: want a redirect with error=%s, got %d %s", param, want, rec.Code, rec.Header().Get("Location"))
		}
	}

	wrongTenant := strings.Replace(authorizeURL(codeRequest(groupsImportApp, "alice@iamlab.example")), tenantID, "common", 1)
	if rec := do(t, h, http.MethodGet, wrongTenant, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("other tenant: want 400, got %d", rec.Code)
	}
}

func TestAuthorizeShowsSignInPageWithoutAKnownUser(t *testing.T) {
	h := testServer().routes()
	params := codeRequest(groupsImportApp, "carol@iamlab.example")
	rec := do(t, h, http.MethodGet, authorizeURL(params), nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `value="bob@iamlab.example"`) || !strings.Contains(body, `name="nonce" value="n-1"`) {
		t.Fatalf("want the sign-in page carrying the request, got %d: %s", rec.Code, body)
	}

	params.Del("login_hint")
	params.Set("username", "bob@iamlab.example")
	submitted := do(t, h, http.MethodPost, "/"+tenantID+"/oauth2/v2.0/authorize", params)
	if submitted.Code != http.StatusFound || !strings.Contains(submitted.Header().Get("Location"), "code=") {
		t.Fatalf("picking a user must sign in, got %d", submitted.Code)
	}
}

func TestTokenResponseEchoesTheRequestedScope(t *testing.T) {
	h := testServer().routes()
	params := codeRequest(groupsImportApp, "alice@iamlab.example")
	params.Set("scope", "openid email")

	rec := do(t, h, http.MethodPost, tokenURL(), redeemForm(signInCode(t, h, params)))
	var resp struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Scope != "openid email" {
		t.Fatalf("want the scope of the authorization request, got %s", rec.Body.String())
	}
}

func TestClaimsFollowTheDirectoryWhenTheCodeIsRedeemed(t *testing.T) {
	srv := testServer()
	h := srv.routes()
	code := signInCode(t, h, codeRequest(groupsImportApp, "alice@iamlab.example"))
	if _, err := srv.dir.setMembership("alice@iamlab.example", "Inventory Managers", false); err != nil {
		t.Fatal(err)
	}

	rec := do(t, h, http.MethodPost, tokenURL(), redeemForm(code))
	var resp struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if groups, _ := verifyWithJWKS(t, h, resp.IDToken)["groups"].([]any); len(groups) != 1 {
		t.Fatalf("want the one group left at redemption, got %v", groups)
	}
}

func TestRedeemDropsExpiredCodes(t *testing.T) {
	srv := testServer()
	h := srv.routes()
	signInCode(t, h, codeRequest(groupsImportApp, "alice@iamlab.example")) // never redeemed

	srv.now = func() time.Time { return time.Now().Add(codeLifetime + time.Second) }
	defer func() { srv.now = time.Now }()
	fresh := signInCode(t, h, codeRequest(groupsImportApp, "bob@iamlab.example"))
	if rec := do(t, h, http.MethodPost, tokenURL(), redeemForm(fresh)); rec.Code != http.StatusOK {
		t.Fatalf("fresh code: want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(srv.codes) != 0 {
		t.Fatalf("the abandoned, expired code must be gone, %d codes left", len(srv.codes))
	}
}

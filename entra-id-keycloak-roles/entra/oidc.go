package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const codeLifetime = 5 * time.Minute

// authCode is an issued authorization code, bound to the user, client and redirect URI it
// was issued for. The ID token's claims are built when the code is redeemed.
type authCode struct {
	upn         string
	app         appRegistration
	scope       string
	nonce       string
	redirectURI string
	expires     time.Time
}

// server implements the endpoints Keycloak uses: authorize, token and keys.
type server struct {
	publicURL string
	dir       *directory
	key       signingKey
	now       func() time.Time

	mu    sync.Mutex
	codes map[string]authCode
}

func newServer(publicURL string, dir *directory, key signingKey) *server {
	return &server{publicURL: publicURL, dir: dir, key: key, now: time.Now, codes: map[string]authCode{}}
}

func (s *server) issuer() string { return s.publicURL + "/" + tenantID + "/v2.0" }

// tenant rejects requests for any tenant but this one.
func (s *server) tenant(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("tenant") != tenantID {
			writeOAuthError(w, http.StatusBadRequest, "invalid_tenant", "unknown tenant "+r.PathValue("tenant"))
			return
		}
		next(w, r)
	}
}

func (s *server) keys(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.key.jwks())
}

//go:embed signin.html
var signInPage string

var signInTemplate = template.Must(template.New("signin").Parse(signInPage))

// authorize signs in the user named by login_hint, or shows a page to pick one. There is no
// password: the lab is about the token, not about authenticating to Entra ID.
func (s *server) authorize(w http.ResponseWriter, r *http.Request) {
	app, ok := s.dir.app(r.FormValue("client_id"))
	if !ok {
		http.Error(w, "unknown client_id: no app registration has this application ID", http.StatusBadRequest)
		return
	}
	redirectURI := r.FormValue("redirect_uri")
	if redirectURI != app.RedirectURI {
		http.Error(w, "redirect_uri is not registered for app "+app.Name, http.StatusBadRequest)
		return
	}
	state := r.FormValue("state")
	if r.FormValue("response_type") != "code" {
		redirectWithError(w, r, redirectURI, state, "unsupported_response_type", "only the code flow is supported")
		return
	}
	scope := r.FormValue("scope")
	if !slices.Contains(strings.Fields(scope), "openid") {
		redirectWithError(w, r, redirectURI, state, "invalid_scope", "scope must include openid")
		return
	}

	username := r.FormValue("username")
	if username == "" {
		username = r.FormValue("login_hint")
	}
	u, ok := s.dir.user(username)
	if !ok {
		s.renderSignIn(w, r)
		return
	}

	code := randomString(32)
	s.mu.Lock()
	s.codes[code] = authCode{
		upn: u.UPN, app: app, scope: scope, nonce: r.FormValue("nonce"), redirectURI: redirectURI,
		expires: s.now().Add(codeLifetime),
	}
	s.mu.Unlock()

	slog.Info("signed in", "user", u.UPN, "app", app.Name)
	redirect(w, r, redirectURI, url.Values{"code": {code}, "state": {state}})
}

func (s *server) renderSignIn(w http.ResponseWriter, r *http.Request) {
	params := map[string]string{}
	for _, name := range []string{"client_id", "redirect_uri", "response_type", "scope", "state", "nonce"} {
		params[name] = r.FormValue(name)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := signInTemplate.Execute(w, map[string]any{"Params": params, "Users": s.dir.userNames()}); err != nil {
		slog.Error("rendering sign-in page failed", "error", err)
	}
}

// token redeems an authorization code for an ID token and an opaque access token.
func (s *server) token(w http.ResponseWriter, r *http.Request) {
	clientID, secret, ok := r.BasicAuth()
	if !ok {
		clientID, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	app, known := s.dir.app(clientID)
	if !known || subtle.ConstantTimeCompare([]byte(secret), []byte(app.ClientSecret)) != 1 {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "client authentication failed")
		return
	}
	if r.PostFormValue("grant_type") != "authorization_code" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code is supported")
		return
	}

	code, err := s.redeem(r.PostFormValue("code"), app.ClientID, r.PostFormValue("redirect_uri"))
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", err.Error())
		return
	}
	u, ok := s.dir.user(code.upn)
	if !ok {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "the user no longer exists")
		return
	}
	idToken, err := s.key.sign(idTokenClaims(s.issuer(), signIn{User: u, App: app, Nonce: code.nonce, At: s.now()}))
	if err != nil {
		slog.Error("signing ID token failed", "error", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "could not sign the ID token")
		return
	}
	slog.Info("issued ID token", "user", u.UPN, "app", app.Name, "groups", len(u.GroupIDs), "overage", overage(u, app))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"token_type":     "Bearer",
		"scope":          code.scope,
		"expires_in":     3599,
		"ext_expires_in": 3599,
		// Entra ID's access token here is for Microsoft Graph, not for the app; this one is opaque.
		"access_token": randomString(48),
		"id_token":     idToken,
	})
}

// redeem removes the code, so it works only once, and checks what it was bound to. It also
// drops expired codes nobody redeemed.
func (s *server) redeem(code, clientID, redirectURI string) (authCode, error) {
	now := s.now()
	s.mu.Lock()
	issued, ok := s.codes[code]
	delete(s.codes, code)
	for other, c := range s.codes {
		if now.After(c.expires) {
			delete(s.codes, other)
		}
	}
	s.mu.Unlock()
	switch {
	case !ok:
		return authCode{}, errors.New("unknown or already used code")
	case now.After(issued.expires):
		return authCode{}, errors.New("code expired")
	case issued.app.ClientID != clientID:
		return authCode{}, errors.New("code was issued to another client")
	case issued.redirectURI != redirectURI:
		return authCode{}, errors.New("redirect_uri does not match the authorization request")
	}
	return issued, nil
}

func redirect(w http.ResponseWriter, r *http.Request, target string, params url.Values) {
	u, err := url.Parse(target)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	query := u.Query()
	for name, values := range params {
		if values[0] != "" {
			query[name] = values
		}
	}
	u.RawQuery = query.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func redirectWithError(w http.ResponseWriter, r *http.Request, redirectURI, state, code, description string) {
	redirect(w, r, redirectURI, url.Values{"error": {code}, "error_description": {description}, "state": {state}})
}

func writeOAuthError(w http.ResponseWriter, status int, code, description string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func randomString(bytes int) string {
	b := make([]byte, bytes)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error since Go 1.24
	return base64.RawURLEncoding.EncodeToString(b)
}

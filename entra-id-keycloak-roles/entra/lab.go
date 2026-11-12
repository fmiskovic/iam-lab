package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

// The /_lab endpoints stand in for an administrator changing the directory in the Entra
// admin center. They are not part of Entra ID's API.

func (s *server) labReset(w http.ResponseWriter, _ *http.Request) {
	s.dir.reset()
	writeJSON(w, http.StatusOK, map[string]string{"status": "directory reset"})
}

// labUser shows a user's group names, so scenarios.sh can report what the directory says.
func (s *server) labUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.dir.user(r.PathValue("upn"))
	if !ok {
		writeOAuthError(w, http.StatusNotFound, "not_found", "unknown user "+r.PathValue("upn"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u.UPN, "groups": s.dir.groupNames(u.GroupIDs)})
}

func (s *server) labMembership(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User   string `json:"user"`
		Group  string `json:"group"`
		Member *bool  `json:"member"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || req.User == "" || req.Group == "" || req.Member == nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", `body must be {"user": "<upn>", "group": "<name>", "member": true|false}`)
		return
	}

	groups, err := s.dir.setMembership(req.User, req.Group, *req.Member)
	switch {
	case errors.Is(err, errUnknownUser), errors.Is(err, errUnknownGroup):
		writeOAuthError(w, http.StatusNotFound, "not_found", err.Error())
	case err != nil:
		writeOAuthError(w, http.StatusInternalServerError, "server_error", err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]any{"user": req.User, "group": req.Group, "member": *req.Member, "groups": groups})
	}
}

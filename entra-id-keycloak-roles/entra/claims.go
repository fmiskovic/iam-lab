package main

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// groupsOverageLimit is Entra ID's limit for the groups claim in a JWT. A user in more
// groups gets an overage claim instead, which points to Microsoft Graph.
// https://learn.microsoft.com/entra/identity-platform/id-token-claims-reference#groups-overage-claim
const groupsOverageLimit = 200

const idTokenLifetime = time.Hour

// signIn is one completed sign-in: who, to which app, and when.
type signIn struct {
	User  user
	App   appRegistration
	Nonce string
	At    time.Time
}

// idTokenClaims builds a v2.0 ID token the way Entra ID does for this app registration.
// It leaves out the claims Keycloak doesn't read (aio, rh, uti, sid).
func idTokenClaims(issuer string, s signIn) jwt.MapClaims {
	claims := jwt.MapClaims{
		"ver":                "2.0",
		"iss":                issuer,
		"aud":                s.App.ClientID,
		"iat":                s.At.Unix(),
		"nbf":                s.At.Unix(),
		"exp":                s.At.Add(idTokenLifetime).Unix(),
		"tid":                tenantID,
		"oid":                s.User.ObjectID,
		"sub":                pairwiseSubject(s.User.ObjectID, s.App.ClientID),
		"name":               s.User.GivenName + " " + s.User.FamilyName,
		"preferred_username": s.User.UPN,
		// email, given_name and family_name are optional claims; this app registration
		// requests them, so Keycloak can create the user without asking for them.
		"email":       s.User.UPN,
		"given_name":  s.User.GivenName,
		"family_name": s.User.FamilyName,
	}
	if s.Nonce != "" {
		claims["nonce"] = s.Nonce
	}
	addGroups(claims, s)
	if roles := assignedRoles(s.User, s.App); len(roles) > 0 {
		claims["roles"] = roles
	}
	return claims
}

// addGroups adds the groups claim: object IDs, never names. Past the overage limit the
// claim is replaced by a pointer to Microsoft Graph's getMemberObjects.
func addGroups(claims jwt.MapClaims, s signIn) {
	switch {
	case s.App.GroupMembershipClaims != emitSecurityGroups:
	case overage(s.User, s.App):
		claims["_claim_names"] = map[string]string{"groups": "src1"}
		claims["_claim_sources"] = map[string]any{
			"src1": map[string]string{
				"endpoint": "https://graph.microsoft.com/v1.0/users/" + s.User.ObjectID + "/getMemberObjects",
			},
		}
	default:
		claims["groups"] = slices.Sorted(slices.Values(s.User.GroupIDs))
	}
}

// overage reports whether the user is in too many groups for this app's groups claim.
func overage(u user, app appRegistration) bool {
	return app.GroupMembershipClaims == emitSecurityGroups && len(u.GroupIDs) > groupsOverageLimit
}

// assignedRoles returns the values of the app roles assigned to a group the user is in.
// Roles aren't subject to the groups overage limit.
func assignedRoles(u user, app appRegistration) []string {
	var roles []string
	for _, role := range app.AppRoles {
		if slices.ContainsFunc(role.AssignedGroupIDs, u.memberOf) {
			roles = append(roles, role.Value)
		}
	}
	return roles
}

// pairwiseSubject mimics Entra ID's sub: stable for one user and app, different for every
// other app. The oid claim is the same in all of them.
func pairwiseSubject(objectID, clientID string) string {
	sum := sha256.Sum256([]byte(tenantID + "/" + objectID + "/" + clientID))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

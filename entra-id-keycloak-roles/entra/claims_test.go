package main

import (
	"slices"
	"testing"
	"time"
)

func testSignIn(t *testing.T, upn, clientID string) signIn {
	t.Helper()
	dir := newDirectory()
	u, ok := dir.user(upn)
	if !ok {
		t.Fatalf("no user %s", upn)
	}
	app, ok := dir.app(clientID)
	if !ok {
		t.Fatalf("no app %s", clientID)
	}
	return signIn{User: u, App: app, Nonce: "n-1", At: time.Unix(1_800_000_000, 0)}
}

const (
	groupsImportApp = "67fc640b-24ea-4efd-9802-eaa3b190a1de"
	groupsForceApp  = "86f7ae1e-46cb-48b5-a61a-4d8d1aaff10e"
	appRolesApp     = "993af0ba-2d7c-4c7e-bba4-97cf98477f99"
)

func TestIDTokenClaimsCarryGroupObjectIDs(t *testing.T) {
	claims := idTokenClaims("http://issuer", testSignIn(t, "alice@iamlab.example", groupsImportApp))

	groups, ok := claims["groups"].([]string)
	if !ok || !slices.Equal(groups, []string{inventoryManagersID, allEmployeesID}) {
		t.Fatalf("want both group object IDs, sorted, got %v", claims["groups"])
	}
	for name, want := range map[string]any{
		"ver": "2.0", "iss": "http://issuer", "aud": groupsImportApp, "tid": tenantID,
		"oid": "c48dcefd-fac3-47ed-bc76-aaae829aa7b4", "preferred_username": "alice@iamlab.example",
		"email": "alice@iamlab.example", "given_name": "Alice", "family_name": "Example",
		"name": "Alice Example", "nonce": "n-1",
		"iat": int64(1_800_000_000), "nbf": int64(1_800_000_000), "exp": int64(1_800_003_600),
	} {
		if claims[name] != want {
			t.Errorf("%s = %v, want %v", name, claims[name], want)
		}
	}
	if _, has := claims["roles"]; has {
		t.Errorf("app without app roles must not emit roles: %v", claims["roles"])
	}
	if _, has := claims["_claim_names"]; has {
		t.Error("two groups must not trigger the overage claim")
	}
}

func TestGroupsOverageStartsAbove200Groups(t *testing.T) {
	s := testSignIn(t, "bob@iamlab.example", groupsForceApp)
	if len(s.User.GroupIDs) != groupsOverageLimit {
		t.Fatalf("Bob must start at exactly the limit, has %d groups", len(s.User.GroupIDs))
	}
	if groups, ok := idTokenClaims("http://issuer", s)["groups"].([]string); !ok || len(groups) != 200 {
		t.Fatalf("200 groups must still be emitted, got %v", len(groups))
	}

	s.User.GroupIDs = append(s.User.GroupIDs, nameUUID(projectGroupName(projectGroups)))
	claims := idTokenClaims("http://issuer", s)
	if _, has := claims["groups"]; has {
		t.Fatal("201 groups must replace the groups claim")
	}
	names, _ := claims["_claim_names"].(map[string]string)
	sources, _ := claims["_claim_sources"].(map[string]any)
	src, _ := sources["src1"].(map[string]string)
	if names["groups"] != "src1" ||
		src["endpoint"] != "https://graph.microsoft.com/v1.0/users/72005285-2e14-48d4-b57d-8006cb9f7fb4/getMemberObjects" {
		t.Fatalf("unexpected overage claim: %v %v", claims["_claim_names"], claims["_claim_sources"])
	}
}

func TestAppRolesIgnoreTheOverageAndGroupSetting(t *testing.T) {
	s := testSignIn(t, "bob@iamlab.example", appRolesApp)
	s.User.GroupIDs = append(s.User.GroupIDs, nameUUID(projectGroupName(projectGroups)))

	claims := idTokenClaims("http://issuer", s)
	if roles, _ := claims["roles"].([]string); !slices.Equal(roles, []string{"Inventory.Manage"}) {
		t.Fatalf("want Inventory.Manage from the group assignment, got %v", claims["roles"])
	}
	for _, name := range []string{"groups", "_claim_names", "_claim_sources"} {
		if _, has := claims[name]; has {
			t.Errorf("groupMembershipClaims None must emit no %s", name)
		}
	}

	s.User.GroupIDs = []string{allEmployeesID}
	if _, has := idTokenClaims("http://issuer", s)["roles"]; has {
		t.Fatal("no role without membership in an assigned group")
	}
}

func TestSubjectIsPairwiseObjectIDIsNot(t *testing.T) {
	a := idTokenClaims("http://issuer", testSignIn(t, "alice@iamlab.example", groupsImportApp))
	b := idTokenClaims("http://issuer", testSignIn(t, "alice@iamlab.example", groupsForceApp))
	if a["sub"] == b["sub"] {
		t.Fatalf("sub must differ per app, both are %v", a["sub"])
	}
	if a["oid"] != b["oid"] {
		t.Fatalf("oid must be the same in every app: %v vs %v", a["oid"], b["oid"])
	}
	again := idTokenClaims("http://issuer", testSignIn(t, "alice@iamlab.example", groupsImportApp))
	if a["sub"] != again["sub"] {
		t.Fatal("sub must be stable for the same user and app")
	}
}

func TestNonceIsOmittedWhenNotRequested(t *testing.T) {
	s := testSignIn(t, "alice@iamlab.example", groupsImportApp)
	s.Nonce = ""
	if _, has := idTokenClaims("http://issuer", s)["nonce"]; has {
		t.Fatal("nonce must only echo a requested nonce")
	}
}

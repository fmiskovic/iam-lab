package main

import (
	"errors"
	"regexp"
	"testing"
)

func TestSeed(t *testing.T) {
	dir := newDirectory()
	if len(dir.groups) != 2+projectGroups {
		t.Fatalf("want %d groups, got %d", 2+projectGroups, len(dir.groups))
	}
	seen := map[string]bool{}
	guid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	for _, g := range dir.groups[2:] {
		if !guid.MatchString(g.ID) {
			t.Fatalf("generated group %s has no version 5 GUID: %s", g.Name, g.ID)
		}
		if seen[g.ID] {
			t.Fatalf("duplicate group ID %s", g.ID)
		}
		seen[g.ID] = true
	}
	if again := newDirectory(); again.groups[2].ID != dir.groups[2].ID {
		t.Fatal("generated IDs must be stable across restarts")
	}
	if got := dir.userNames(); len(got) != 2 || got[0] != "alice@iamlab.example" || got[1] != "bob@iamlab.example" {
		t.Fatalf("unexpected users %v", got)
	}
}

func TestUserLookupIsCaseInsensitiveAndReturnsACopy(t *testing.T) {
	dir := newDirectory()
	u, ok := dir.user("Alice@IAMLab.example")
	if !ok {
		t.Fatal("UPN lookup must ignore case")
	}
	u.GroupIDs[0] = "changed"
	if again, _ := dir.user("alice@iamlab.example"); again.GroupIDs[0] == "changed" {
		t.Fatal("callers must not be able to change the directory through a returned user")
	}
}

func TestSetMembershipAndReset(t *testing.T) {
	dir := newDirectory()

	count, err := dir.setMembership("bob@iamlab.example", "Project 199", true)
	if err != nil || count != 201 {
		t.Fatalf("want 201 groups, got %d, %v", count, err)
	}
	if count, _ := dir.setMembership("bob@iamlab.example", "project 199", true); count != 201 {
		t.Fatalf("adding twice must not duplicate the membership, got %d", count)
	}
	if count, err := dir.setMembership("alice@iamlab.example", "Inventory Managers", false); err != nil || count != 1 {
		t.Fatalf("want 1 group left, got %d, %v", count, err)
	}
	if u, _ := dir.user("alice@iamlab.example"); u.memberOf(inventoryManagersID) {
		t.Fatal("Alice must have left Inventory Managers")
	}

	dir.reset()
	if u, _ := dir.user("alice@iamlab.example"); !u.memberOf(inventoryManagersID) {
		t.Fatal("reset must restore the seed memberships")
	}
	if u, _ := dir.user("bob@iamlab.example"); len(u.GroupIDs) != groupsOverageLimit {
		t.Fatalf("reset must restore Bob's %d groups, got %d", groupsOverageLimit, len(u.GroupIDs))
	}
}

func TestSetMembershipRejectsUnknownNames(t *testing.T) {
	dir := newDirectory()
	if _, err := dir.setMembership("carol@iamlab.example", "All Employees", true); !errors.Is(err, errUnknownUser) {
		t.Fatalf("want errUnknownUser, got %v", err)
	}
	if _, err := dir.setMembership("alice@iamlab.example", "Payroll", true); !errors.Is(err, errUnknownGroup) {
		t.Fatalf("want errUnknownGroup, got %v", err)
	}
}

package main

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The lab's fixed directory. The IDs are random GUIDs, fixed so that Terraform can refer to
// them and every run produces the same tokens.
const (
	tenantID = "39119d9f-8874-466c-9bd5-5e6e876bb71e"

	inventoryManagersID = "1dee50ea-d643-422f-b847-821f98094c55"
	allEmployeesID      = "a5d31fe9-b60e-4a90-8b43-c3f4399b04ef"

	// projectGroups is how many "Project NNN" groups exist. Bob starts in 198 of them.
	projectGroups = 199
)

var (
	errUnknownUser  = errors.New("unknown user")
	errUnknownGroup = errors.New("unknown group")
)

type group struct {
	ID   string
	Name string
}

type user struct {
	ObjectID   string
	UPN        string
	GivenName  string
	FamilyName string
	// GroupIDs are the groups the user is a direct member of.
	GroupIDs []string
}

func (u user) memberOf(groupID string) bool { return slices.Contains(u.GroupIDs, groupID) }

// appRole is an app role defined on an app registration and assigned to groups.
type appRole struct {
	Value            string
	AssignedGroupIDs []string
}

// groupMembershipClaims is the app registration's manifest setting of the same name. Entra
// ID has more values (ApplicationGroup, DirectoryRole, All); the lab uses these two.
type groupMembershipClaims string

const (
	// emitNoGroups leaves the groups claim out.
	emitNoGroups groupMembershipClaims = "None"
	// emitSecurityGroups puts the user's security groups in the groups claim. Every group in
	// this directory is a security group.
	emitSecurityGroups groupMembershipClaims = "SecurityGroup"
)

// appRegistration holds what Entra ID knows about one client: its credentials, redirect
// URIs and the token configuration that decides the groups and roles claims.
type appRegistration struct {
	Name                  string
	ClientID              string
	ClientSecret          string
	RedirectURI           string
	GroupMembershipClaims groupMembershipClaims
	AppRoles              []appRole
}

// directory is the tenant. Users' memberships change through the lab control endpoints;
// everything else is fixed.
type directory struct {
	mu     sync.Mutex
	groups []group
	users  map[string]user // by lower-case UPN
	apps   map[string]appRegistration
}

func newDirectory() *directory {
	d := &directory{groups: seedGroups(), apps: map[string]appRegistration{}}
	for _, app := range seedApps() {
		d.apps[app.ClientID] = app
	}
	d.reset()
	return d
}

// reset restores every user's memberships to the seed.
func (d *directory) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.users = map[string]user{}
	for _, u := range seedUsers() {
		d.users[strings.ToLower(u.UPN)] = u
	}
}

func (d *directory) user(upn string) (user, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	u, ok := d.users[strings.ToLower(upn)]
	if ok {
		u.GroupIDs = slices.Clone(u.GroupIDs)
	}
	return u, ok
}

func (d *directory) app(clientID string) (appRegistration, bool) {
	app, ok := d.apps[clientID]
	return app, ok
}

func (d *directory) groupByName(name string) (group, bool) {
	for _, g := range d.groups {
		if strings.EqualFold(g.Name, name) {
			return g, true
		}
	}
	return group{}, false
}

// setMembership adds the user to the group or removes them, like an admin would in the
// portal, and returns the user's new number of groups.
func (d *directory) setMembership(upn, groupName string, member bool) (int, error) {
	g, ok := d.groupByName(groupName)
	if !ok {
		return 0, fmt.Errorf("%w %q", errUnknownGroup, groupName)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	key := strings.ToLower(upn)
	u, ok := d.users[key]
	if !ok {
		return 0, fmt.Errorf("%w %q", errUnknownUser, upn)
	}
	groupIDs := slices.DeleteFunc(slices.Clone(u.GroupIDs), func(id string) bool { return id == g.ID })
	if member {
		groupIDs = append(groupIDs, g.ID)
	}
	u.GroupIDs = groupIDs
	d.users[key] = u
	return len(groupIDs), nil
}

// groupNames returns the display names of the given groups, sorted.
func (d *directory) groupNames(groupIDs []string) []string {
	names := make([]string, 0, len(groupIDs))
	for _, g := range d.groups {
		if slices.Contains(groupIDs, g.ID) {
			names = append(names, g.Name)
		}
	}
	slices.Sort(names)
	return names
}

func (d *directory) userNames() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	names := make([]string, 0, len(d.users))
	for _, u := range d.users {
		names = append(names, u.UPN)
	}
	slices.Sort(names)
	return names
}

func seedGroups() []group {
	groups := []group{
		{ID: inventoryManagersID, Name: "Inventory Managers"},
		{ID: allEmployeesID, Name: "All Employees"},
	}
	for i := 1; i <= projectGroups; i++ {
		name := projectGroupName(i)
		groups = append(groups, group{ID: nameUUID(name), Name: name})
	}
	return groups
}

func projectGroupName(i int) string { return fmt.Sprintf("Project %03d", i) }

func seedUsers() []user {
	bobGroups := []string{inventoryManagersID, allEmployeesID}
	for i := 1; i < projectGroups; i++ {
		bobGroups = append(bobGroups, nameUUID(projectGroupName(i)))
	}
	return []user{
		{
			ObjectID: "c48dcefd-fac3-47ed-bc76-aaae829aa7b4", UPN: "alice@iamlab.example",
			GivenName: "Alice", FamilyName: "Example",
			GroupIDs: []string{inventoryManagersID, allEmployeesID},
		},
		{
			ObjectID: "72005285-2e14-48d4-b57d-8006cb9f7fb4", UPN: "bob@iamlab.example",
			GivenName: "Bob", FamilyName: "Example",
			GroupIDs: bobGroups,
		},
	}
}

// seedApps registers one app per Keycloak realm in the lab. Each realm is a separate
// client of Entra ID, as it would be in a real tenant.
func seedApps() []appRegistration {
	inventoryManage := appRole{Value: "Inventory.Manage", AssignedGroupIDs: []string{inventoryManagersID}}
	return []appRegistration{
		{
			Name: "Keycloak groups-import", ClientID: "67fc640b-24ea-4efd-9802-eaa3b190a1de",
			ClientSecret: "groups-import-secret", RedirectURI: brokerEndpoint("groups-import"),
			GroupMembershipClaims: emitSecurityGroups,
		},
		{
			Name: "Keycloak groups-default", ClientID: "75d5f11b-0b8d-4738-9478-64917ee75c4e",
			ClientSecret: "groups-default-secret", RedirectURI: brokerEndpoint("groups-default"),
			GroupMembershipClaims: emitSecurityGroups,
		},
		{
			Name: "Keycloak groups-force", ClientID: "86f7ae1e-46cb-48b5-a61a-4d8d1aaff10e",
			ClientSecret: "groups-force-secret", RedirectURI: brokerEndpoint("groups-force"),
			GroupMembershipClaims: emitSecurityGroups,
		},
		{
			Name: "Keycloak app-roles", ClientID: "993af0ba-2d7c-4c7e-bba4-97cf98477f99",
			ClientSecret: "app-roles-secret", RedirectURI: brokerEndpoint("app-roles"),
			GroupMembershipClaims: emitNoGroups,
			AppRoles:              []appRole{inventoryManage},
		},
	}
}

func brokerEndpoint(realm string) string {
	return "http://localhost:8080/realms/" + realm + "/broker/entra/endpoint"
}

// nameUUID derives a stable GUID from a name (UUID version 5 layout), so generated groups
// keep their object IDs across restarts.
func nameUUID(name string) string {
	sum := sha1.Sum([]byte(tenantID + "/" + name))
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

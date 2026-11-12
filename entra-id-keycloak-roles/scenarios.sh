#!/usr/bin/env bash
# Signs Alice and Bob in through Entra ID (the lab's stand-in) in four realms, changes their
# group memberships the way an admin would, and compares the inventory-manager role that
# Keycloak grants with what the directory says. Then diagnoses Bob's missing role.
# Requires: curl, jq, and the provisioned lab (see README.md).
set -euo pipefail
cd "$(dirname "$0")"

KC_URL="${KC_URL:-http://localhost:8080}"
ENTRA_URL="${ENTRA_URL:-http://localhost:8090}"
REALMS="groups-import groups-default groups-force app-roles"
USERS="alice bob"
DOMAIN="iamlab.example"
REDIRECT_URI="http://localhost:3000/callback"
REDIRECT_URI_ENCODED="http%3A%2F%2Flocalhost%3A3000%2Fcallback"

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# Print the payload of a JWT (base64url-decoded, padding restored).
payload() {
  local part
  part=$(cut -d. -f2 <<<"$1" | tr '_-' '/+')
  case $(( ${#part} % 4 )) in
    2) part="$part==" ;;
    3) part="$part=" ;;
  esac
  base64 -d <<<"$part"
}

# Sign in to the portal client of a realm through Entra ID, like a browser would: follow
# every redirect, then redeem the code. Prints Keycloak's token response. Args: realm, user.
sign_in() {
  local realm=$1 user=$2 jar="$WORK/cookies" url status next code
  rm -f "$jar"
  url="$KC_URL/realms/$realm/protocol/openid-connect/auth?client_id=portal&response_type=code&scope=openid"
  url="$url&redirect_uri=$REDIRECT_URI_ENCODED&state=lab&kc_idp_hint=entra&login_hint=$user%40$DOMAIN"
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    read -r status next < <(curl -sS -b "$jar" -c "$jar" -o "$WORK/page.html" -w '%{http_code} %{redirect_url}\n' "$url")
    if [[ $next == "$REDIRECT_URI"* ]]; then
      code=$(sed -E 's/.*[?&]code=([^&]+).*/\1/' <<<"$next")
      curl -sS "$KC_URL/realms/$realm/protocol/openid-connect/token" -d grant_type=authorization_code \
        -d client_id=portal -d client_secret=portal-secret -d code="$code" --data-urlencode redirect_uri="$REDIRECT_URI"
      return
    fi
    if [[ $status != 30[123] ]]; then
      echo "Sign-in of $user in $realm stopped at HTTP $status: $(grep -o '<title>[^<]*' "$WORK/page.html" || true)" >&2
      exit 1
    fi
    url=$next
  done
  echo "Sign-in of $user in $realm did not finish." >&2
  exit 1
}

# Refresh a token in the same Keycloak session. Entra ID is not involved. Args: realm, token response.
refresh() {
  curl -sS "$KC_URL/realms/$1/protocol/openid-connect/token" -d grant_type=refresh_token \
    -d client_id=portal -d client_secret=portal-secret -d refresh_token="$(jq -r .refresh_token <<<"$2")"
}

# "yes" if the access token carries the realm role inventory-manager. Arg: token response.
has_role() {
  local token
  token=$(jq -r '.access_token // empty' <<<"$1")
  [[ -n $token ]] || { echo "Keycloak returned no access token: $1" >&2; exit 1; }
  payload "$token" | jq -r 'if (.realm_access.roles // []) | index("inventory-manager") then "yes" else "no" end'
}

# The ID token Entra ID sent at the last sign-in, as Keycloak stored it. Read through the
# broker token endpoint with the user's own access token. Args: realm, token response.
entra_id_token() {
  local response
  response=$(curl -sS "$KC_URL/realms/$1/broker/entra/token" -H "Authorization: Bearer $(jq -r .access_token <<<"$2")")
  jq -er '.id_token // empty' <<<"$response" || { echo "No stored Entra ID token in $1: $response" >&2; exit 1; }
}

# One line about what that ID token said on groups and roles. Arg: ID token.
summarize() {
  payload "$1" | jq -r '
    if ._claim_names.groups then "groups overage, no groups claim"
    elif .groups then "groups: \(.groups | length) object ID\(if (.groups | length) == 1 then "" else "s" end)"
    elif .roles then "roles: \(.roles | join(", "))"
    else "no groups, no roles" end'
}

# "yes" if the directory has the user in Inventory Managers, the group behind the role. Arg: user.
directory_says() {
  curl -fsS "$ENTRA_URL/_lab/users/$1@$DOMAIN" |
    jq -r 'if .groups | index("Inventory Managers") then "yes" else "no" end'
}

admin_token() {
  curl -sS "$KC_URL/realms/master/protocol/openid-connect/token" -d client_id=admin-cli \
    -d username=admin -d password=admin -d grant_type=password | jq -r .access_token
}

# The row README.md describes for a phase, realm and user: what Entra ID sent, what the
# directory says, and whether Keycloak grants the role, separated by "|".
expected_row() {
  local sent directory=yes keycloak=yes
  case $1/$3 in during/alice | after/alice) directory=no ;; esac
  case $1/$2/$3 in
    during/*) sent="(not asked)" ;;
    before/app-roles/* | after/app-roles/bob) sent="roles: Inventory.Manage" ;;
    after/app-roles/alice) sent="no groups, no roles" ;;
    before/*/alice) sent="groups: 2 object IDs" ;;
    before/*/bob) sent="groups: 200 object IDs" ;;
    after/*/alice) sent="groups: 1 object ID" ;;
    after/*/bob) sent="groups overage, no groups claim" ;;
  esac
  case $1/$2/$3 in
    after/groups-import/*) keycloak=yes ;;
    after/groups-default/bob | after/groups-force/bob | after/*/alice) keycloak=no ;;
  esac
  echo "$sent|$directory|$keycloak"
}

ROW=0
DIFFERENCES=0

# Print one row and compare it with README.md. Args: phase, realm, user, what Entra ID sent,
# directory, Keycloak.
row() {
  local result=ok want_sent want_directory want_keycloak
  ROW=$((ROW + 1))
  if [[ $5 == yes && $6 == no ]]; then result="role missing"; fi
  if [[ $5 == no && $6 == yes ]]; then result="role kept after removal"; fi
  printf '%3s  %-15s %-6s %-32s %-10s %-9s %s\n' "$ROW" "$2" "$3" "$4" "$5" "$6" "$result"
  IFS='|' read -r want_sent want_directory want_keycloak <<<"$(expected_row "$1" "$2" "$3")"
  if [[ "$4|$5|$6" != "$want_sent|$want_directory|$want_keycloak" ]]; then
    DIFFERENCES=$((DIFFERENCES + 1))
    printf '       FAIL: README.md expects "%s", directory %s, Keycloak %s\n' "$want_sent" "$want_directory" "$want_keycloak"
  fi
}

# Print the row for a sign-in through Entra ID. Args: phase, realm, user, token response.
sign_in_row() {
  local id_token sent directory role
  id_token=$(entra_id_token "$2" "$4")
  sent=$(summarize "$id_token")
  directory=$(directory_says "$3")
  role=$(has_role "$4")
  row "$1" "$2" "$3" "$sent" "$directory" "$role"
}

header() {
  printf '\n\033[1m== %s ==\033[0m\n' "$1"
  printf '%3s  %-15s %-6s %-32s %-10s %s\n' "#" "Realm" "User" "Entra ID sent" "Directory" "Keycloak"
}

for _ in $(seq 1 20); do
  curl -fs -o /dev/null "$KC_URL/realms/app-roles" && break
  echo "Waiting for the provisioned realms at $KC_URL (run: docker compose run --rm terraform) ..."
  sleep 3
done
curl -fs -o /dev/null "$KC_URL/realms/app-roles" || { echo "Realms not found. Provision them first." >&2; exit 1; }

echo "Resetting the directory and deleting Alice and Bob from Keycloak, so every sign-in below starts fresh ..."
curl -fsS -o /dev/null -X POST "$ENTRA_URL/_lab/reset"
ADMIN_TOKEN=$(admin_token)
for realm in $REALMS; do
  for user in $USERS; do
    id=$(curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" \
      "$KC_URL/admin/realms/$realm/users?username=$user@$DOMAIN&exact=true" | jq -r '.[0].id // empty')
    [[ -z $id ]] || curl -fsS -X DELETE -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/users/$id"
  done
  curl -fsS -X DELETE -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/events"
  curl -fsS -X DELETE -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/admin-events"
done

printf '\n\033[1m== The realms, as Keycloak has them ==\033[0m\n'
printf '     %-15s %-10s %-7s %s\n' "Realm" "Sync mode" "Claim" "Value that grants inventory-manager"
for realm in $REALMS; do
  sync_mode=$(curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/identity-provider/instances/entra" |
    jq -r .config.syncMode)
  if ! mapper=$(curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/identity-provider/instances/entra/mappers" |
    jq -er 'first(.[].config) | "\(.claim) \(.["claim.value"])"') ||
    ! curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$KC_URL/admin/realms/$realm/clients?clientId=portal" | jq -e 'length == 1' >/dev/null; then
    echo "Realm $realm isn't fully provisioned yet. Run: docker compose run --rm terraform" >&2
    exit 1
  fi
  read -r claim value <<<"$mapper"
  printf '     %-15s %-10s %-7s %s\n' "$realm" "$sync_mode" "$claim" "$value"
done

header "First sign-in: Alice is in 2 groups, Bob in 200"
for realm in $REALMS; do
  for user in $USERS; do
    tokens=$(sign_in "$realm" "$user")
    echo "$tokens" >"$WORK/$realm-$user.json"
    sign_in_row before "$realm" "$user" "$tokens"
  done
done

for realm in groups-force app-roles; do
  printf "\nAlice's ID token from Entra ID, as stored in %s:\n" "$realm"
  id_token=$(entra_id_token "$realm" "$(cat "$WORK/$realm-alice.json")")
  payload "$id_token" | jq -c '{aud, sub, oid, preferred_username, groups, roles}'
done

printf '\n\033[1m== The directory changes ==\033[0m\n'
curl -fsS -X POST "$ENTRA_URL/_lab/memberships" -d "{\"user\":\"bob@$DOMAIN\",\"group\":\"Project 199\",\"member\":true}" |
  jq -r '"     \(.user) joins \(.group): now in \(.groups) groups"'
curl -fsS -X POST "$ENTRA_URL/_lab/memberships" -d "{\"user\":\"alice@$DOMAIN\",\"group\":\"Inventory Managers\",\"member\":false}" |
  jq -r '"     \(.user) leaves \(.group): now in \(.groups) group"'

header "Same Keycloak session, token refreshed"
for realm in $REALMS; do
  for user in $USERS; do
    tokens=$(refresh "$realm" "$(cat "$WORK/$realm-$user.json")")
    directory=$(directory_says "$user")
    role=$(has_role "$tokens")
    row during "$realm" "$user" "(not asked)" "$directory" "$role"
  done
done

header "Next sign-in through Entra ID"
for realm in $REALMS; do
  for user in $USERS; do
    tokens=$(sign_in "$realm" "$user")
    echo "$tokens" >"$WORK/$realm-$user.json"
    sign_in_row after "$realm" "$user" "$tokens"
  done
done

printf '\n\033[1m== Diagnosis: Bob in groups-force ==\033[0m\n'
ADMIN_TOKEN=$(admin_token)
ADMIN="$KC_URL/admin/realms/groups-force"
bob_id=$(curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/users?username=bob@$DOMAIN&exact=true" | jq -r '.[0].id')

echo "1. Bob's realm role mappings:"
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/users/$bob_id/role-mappings/realm" | jq -c '[.[].name]'
echo "2. The mapper that grants inventory-manager, and the identity provider's sync mode:"
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/identity-provider/instances/entra/mappers" |
  jq -c '.[] | {name, claim: .config.claim, value: .config["claim.value"], syncMode: .config.syncMode}'
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/identity-provider/instances/entra" | jq -c '{syncMode: .config.syncMode}'
echo "3. What Entra ID sent at his last sign-in (stored token, read through the broker endpoint):"
id_token=$(entra_id_token groups-force "$(cat "$WORK/groups-force-bob.json")")
payload "$id_token" | jq '{oid, preferred_username, groups, _claim_names, _claim_sources}'
echo "4. What Keycloak's events recorded since the reset:"
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/events?user=$bob_id" |
  jq -r '"   Bob: " + ([.[].type] | group_by(.) | map("\(.[0]) x\(length)") | join(", "))'
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" "$ADMIN/admin-events" | jq -r '"   admin events in the realm: \(length)"'

if (( DIFFERENCES > 0 )); then
  printf '\n%s of %s rows differ from the results in README.md.\n' "$DIFFERENCES" "$ROW"
  exit 1
fi
printf '\nAll %s rows match the results in README.md.\n' "$ROW"

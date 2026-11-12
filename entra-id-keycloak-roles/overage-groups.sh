#!/usr/bin/env bash
# Puts a test user of your own Entra ID tenant in 201 new security groups, one more than
# Entra ID puts in the groups claim of a JWT, and deletes the groups again. In between, a
# sign-in with real-tenant.sh shows what Entra ID sends instead of the groups claim.
# See "Check the groups overage" in README.md.
# Requires: the Azure CLI, signed in to the test tenant, and jq.
#
#   ./overage-groups.sh add <tenant ID> <user principal name>
#   ./overage-groups.sh remove <tenant ID>
set -euo pipefail

GRAPH="https://graph.microsoft.com/v1.0"
PREFIX="iam-lab-overage-" # display name and mail nickname of every group this script creates
COUNT=201
BATCH_SIZE=20 # the most requests Microsoft Graph accepts in one JSON batch
ATTEMPTS=5

usage() {
  echo "Usage: $0 add <tenant ID> <user principal name>" >&2
  echo "       $0 remove <tenant ID>" >&2
  exit 2
}

fail() {
  echo # end the progress line
  echo "$1" >&2
  echo "Nothing is rolled back. To delete the groups that exist now: $0 remove $TENANT" >&2
  exit 1
}

# Stops unless the Azure CLI is signed in to the tenant named on the command line, so the
# groups can't end up in another tenant, such as the one you work in.
require_tenant() {
  local current
  current=$(az account show --query tenantId -o tsv 2>/dev/null) || {
    echo "The Azure CLI isn't signed in. Run: az login --tenant $TENANT --allow-no-subscriptions" >&2
    exit 1
  }
  if [[ $current != "$TENANT" ]]; then
    echo "The Azure CLI is signed in to tenant $current, not $TENANT." >&2
    echo "Run: az login --tenant $TENANT --allow-no-subscriptions" >&2
    exit 1
  fi
}

# Prints the object IDs of the groups this script created, one per line.
lab_groups() {
  az rest --uri "$GRAPH/groups?\$filter=startswith(displayName,'$PREFIX')&\$select=id&\$top=999" \
    --query 'value[].id' -o tsv
}

# Sends the requests (a JSON array) to Microsoft Graph in JSON batches and retries the ones
# that were throttled. Stops at the first request that ends with another status than $2.
send() {
  local requests=$1 expected=$2 total offset batch responses refused throttled delay attempt
  total=$(jq length <<<"$requests")
  for (( offset = 0; offset < total; offset += BATCH_SIZE )); do
    batch=$(jq -c --argjson from "$offset" --argjson size "$BATCH_SIZE" '{requests: .[$from:$from + $size]}' <<<"$requests")
    for (( attempt = 1; ; attempt++ )); do
      responses=$(az rest --method post --uri "$GRAPH/\$batch" --body "$batch") || fail "The batch request failed."
      refused=$(jq -r --argjson ok "$expected" '.responses[] | select(.status != $ok and .status != 429) |
        "   request \(.id): \(.status) \(.body.error.message // "")"' <<<"$responses")
      [[ -z $refused ]] || fail "Microsoft Graph refused:"$'\n'"$refused"
      throttled=$(jq -c '[.responses[] | select(.status == 429) | .id]' <<<"$responses")
      [[ $throttled != "[]" ]] || break
      (( attempt < ATTEMPTS )) || fail "Microsoft Graph still throttles after $ATTEMPTS attempts."
      delay=$(jq '[.responses[] | select(.status == 429) | .headers // {} | to_entries[] |
        select(.key | ascii_downcase == "retry-after") | .value | tonumber] | max // 10' <<<"$responses")
      sleep "$delay"
      batch=$(jq -c --argjson ids "$throttled" '{requests: [.requests[] | select(.id as $id | $ids | index($id))]}' <<<"$batch")
    done
    printf '\r   %d of %d' "$(( offset + BATCH_SIZE < total ? offset + BATCH_SIZE : total ))" "$total"
  done
  echo
}

add() {
  local upn=$1 user_id existing requests groups
  user_id=$(az ad user show --id "$upn" --query id -o tsv) || {
    echo "No user $upn in tenant $TENANT." >&2
    exit 1
  }
  existing=$(lab_groups)
  if [[ -n $existing ]]; then
    echo "$(grep -c . <<<"$existing") groups named $PREFIX* exist from an earlier run." \
      "Delete them first: $0 remove $TENANT" >&2
    exit 1
  fi

  echo "Creating $COUNT security groups, ${PREFIX}001 to $PREFIX$COUNT, with $upn as their member:"
  requests=$(jq -nc --arg member "$GRAPH/users/$user_id" --arg prefix "$PREFIX" --argjson count "$COUNT" '
    [range(1; $count + 1) | tostring | ("00" + .)[-3:] as $n | {
      id: $n, method: "POST", url: "/groups", headers: {"Content-Type": "application/json"},
      body: {
        displayName: ($prefix + $n), mailNickname: ($prefix + $n), mailEnabled: false, securityEnabled: true,
        description: "Created by overage-groups.sh of the iam-lab entra-id-keycloak-roles lab. Safe to delete.",
        "members@odata.bind": [$member]
      }}]')
  send "$requests" 201

  groups=$(az rest --method post --uri "$GRAPH/users/$user_id/getMemberGroups" \
    --body '{"securityEnabledOnly": true}' --query 'length(value)' -o tsv)
  echo "$upn is now in $groups security groups. Entra ID puts at most 200 in the groups claim of a JWT."
  echo "New memberships can take a minute to reach sign-ins. Then run ./real-tenant.sh, and afterwards:"
  echo "   $0 remove $TENANT"
}

remove() {
  local requests
  requests=$(lab_groups | jq -Rnc '[inputs | select(length > 0) | {id: ., method: "DELETE", url: "/groups/\(.)"}]')
  if [[ $requests == "[]" ]]; then
    echo "No groups named $PREFIX* in tenant $TENANT."
    return
  fi
  echo "Deleting $(jq length <<<"$requests") groups named $PREFIX*:"
  send "$requests" 204
  echo "Done. Groups created seconds ago may not be listed yet; if in doubt, run remove again."
}

command -v az >/dev/null || { echo "This script needs the Azure CLI (az)." >&2; exit 1; }
command -v jq >/dev/null || { echo "This script needs jq." >&2; exit 1; }

case ${1:-} in
  add)
    [[ $# -eq 3 ]] || usage
    TENANT=$2
    require_tenant
    add "$3"
    ;;
  remove)
    [[ $# -eq 2 ]] || usage
    TENANT=$2
    require_tenant
    remove
    ;;
  *) usage ;;
esac

#!/usr/bin/env bash
# Signs you in to the app-roles realm through your own Entra ID tenant, then prints the
# shape of the ID token Entra ID sent, without the values that identify you, and whether
# Keycloak granted inventory-manager. See "Check against your own tenant" and "Check the
# groups overage" in README.md.
# Requires: curl, jq, and the lab provisioned with the real_tenant_* variables.
set -euo pipefail
cd "$(dirname "$0")"

KC_URL="${KC_URL:-http://localhost:8080}"
REALM="${REALM:-app-roles}"
IDP="${IDP:-entra-real}"
REDIRECT_URI="http://localhost:3000/callback"
REDIRECT_URI_ENCODED="http%3A%2F%2Flocalhost%3A3000%2Fcallback"

# Print the payload (or with part=1, the header) of a JWT, base64url-decoded.
decode() {
  local part
  part=$(cut -d. -f"${2:-2}" <<<"$1" | tr '_-' '/+')
  case $(( ${#part} % 4 )) in
    2) part="$part==" ;;
    3) part="$part=" ;;
  esac
  base64 -d <<<"$part"
}

curl -fs -o /dev/null "$KC_URL/realms/$REALM" || {
  echo "Realm $REALM not found. Provision the lab first (README.md)." >&2
  exit 1
}

# prompt=login: without it, a second run in the same browser reuses the Keycloak session of
# the first, never reaches Entra ID, and shows the token stored at the first sign-in.
# Keycloak passes it on, so Entra ID asks for the password again.
echo "1. Open this URL in a browser and sign in with your test user:"
echo
echo "   $KC_URL/realms/$REALM/protocol/openid-connect/auth?client_id=portal&response_type=code&scope=openid&redirect_uri=$REDIRECT_URI_ENCODED&state=real&kc_idp_hint=$IDP&prompt=login"
echo
echo "2. The browser ends on $REDIRECT_URI?... with an error page, because nothing listens there."
read -r -p "   Paste that address here within a minute: " callback

code=$(sed -nE 's/.*[?&]code=([^&]+).*/\1/p' <<<"$callback")
[[ -n $code ]] || { echo "No code in that address." >&2; exit 1; }

tokens=$(curl -sS "$KC_URL/realms/$REALM/protocol/openid-connect/token" -d grant_type=authorization_code \
  -d client_id=portal -d client_secret=portal-secret -d code="$code" --data-urlencode redirect_uri="$REDIRECT_URI")
access_token=$(jq -r '.access_token // empty' <<<"$tokens")
[[ -n $access_token ]] || { echo "Keycloak returned no access token: $tokens" >&2; exit 1; }

response=$(curl -sS "$KC_URL/realms/$REALM/broker/$IDP/token" -H "Authorization: Bearer $access_token")
id_token=$(jq -er '.id_token // empty' <<<"$response") || {
  echo "No stored token from $IDP: $response. Was the lab provisioned with the real_tenant_* variables?" >&2
  exit 1
}

echo
echo "ID token header, as Entra ID sent it:"
decode "$id_token" 1 | jq -c '{alg, typ, kid: (if .kid then "(present)" else null end)}'

echo "ID token claims, values that identify you left out:"
decode "$id_token" | jq -r --arg guid '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' '
  . as $t | keys[] as $k | $t[$k] as $v |
  "   \($k | .+ (" " * (20 - length)))" + (
    if $k == "ver" or $k == "roles" or $k == "_claim_names" then ($v | tojson)
    elif $k == "groups" then "\($v | length) value\(if ($v | length) == 1 then "" else "s" end), " + (if all($v[]; test($guid)) then "all object IDs (GUIDs)" else "not all GUIDs" end)
    elif $k == "iss" then ($v | sub("[0-9a-f-]{36}"; "<tenant ID>"))
    elif $k == "_claim_sources" then ($v | tojson | gsub("[0-9a-f-]{36}"; "<object ID>"))
    elif ($v | type) == "string" and ($v | test($guid)) then "a GUID"
    else ($v | type) end)'
decode "$id_token" | jq -r 'if has("typ") then "   typ claim present: \(.typ)" else "   (no typ claim)" end'

echo
decode "$id_token" | jq -r '
  if has("groups") then "Groups: the groups claim lists \(.groups | length) groups."
  elif ._claim_names.groups then "Groups: overage. No groups claim; _claim_names points to Microsoft Graph instead."
  else "Groups: neither a groups claim nor an overage claim. Does the app registration emit groups?" end'

echo
decode "$access_token" | jq -r '"Keycloak gave inventory-manager: " + (if (.realm_access.roles // []) | index("inventory-manager") then "yes" else "no" end)'

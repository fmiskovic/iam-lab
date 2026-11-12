# The application users sign in to. scenarios.sh plays its part: it starts the code flow
# with kc_idp_hint=entra, so Keycloak sends the user straight to Entra ID.
resource "keycloak_openid_client" "portal" {
  for_each = local.variants

  realm_id  = keycloak_realm.lab[each.key].id
  client_id = "portal"
  name      = "Portal"

  access_type                  = "CONFIDENTIAL"
  client_secret                = var.portal_secret
  standard_flow_enabled        = true
  direct_access_grants_enabled = false
  service_accounts_enabled     = false
  valid_redirect_uris          = ["http://localhost:3000/callback"]

  # Only the roles mapped below reach the portal's tokens.
  full_scope_allowed = false
}

resource "keycloak_generic_role_mapper" "portal_inventory_manager" {
  for_each = local.variants

  realm_id  = keycloak_realm.lab[each.key].id
  client_id = keycloak_openid_client.portal[each.key].id
  role_id   = keycloak_role.inventory_manager[each.key].id
}

# broker.read-token lets the portal's token read the stored Entra ID token: the diagnosis
# step in scenarios.sh. Users get the role from add_read_token_role_on_create.
data "keycloak_openid_client" "broker" {
  for_each = local.variants

  realm_id  = keycloak_realm.lab[each.key].id
  client_id = "broker"
}

data "keycloak_role" "read_token" {
  for_each = local.variants

  realm_id  = keycloak_realm.lab[each.key].id
  client_id = data.keycloak_openid_client.broker[each.key].id
  name      = "read-token"
}

resource "keycloak_generic_role_mapper" "portal_read_token" {
  for_each = local.variants

  realm_id  = keycloak_realm.lab[each.key].id
  client_id = keycloak_openid_client.portal[each.key].id
  role_id   = data.keycloak_role.read_token[each.key].id
}

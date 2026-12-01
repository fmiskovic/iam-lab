# Two clients for the same app, so both flows can be compared with the same users and the
# same credentials. Credentials belong to the realm, not to a client.
locals {
  clients = {
    # Keycloak's built-in browser flow, with passkeys enabled in the realm.
    "portal-builtin" = null
    # The browser-network flow: a second factor outside the store, for password sign-ins.
    "portal" = keycloak_authentication_flow.network.id
  }
}

resource "keycloak_openid_client" "portal" {
  for_each = local.clients

  realm_id      = keycloak_realm.passkeys.id
  client_id     = each.key
  name          = "Portal (${each.value == null ? "built-in browser flow" : "browser-network flow"})"
  access_type   = "CONFIDENTIAL"
  client_secret = var.client_secret

  standard_flow_enabled        = true
  direct_access_grants_enabled = false # a password grant would skip every browser flow
  valid_redirect_uris          = [var.redirect_uri]

  dynamic "authentication_flow_binding_overrides" {
    for_each = each.value == null ? [] : [each.value]
    content {
      browser_id = authentication_flow_binding_overrides.value
    }
  }
}

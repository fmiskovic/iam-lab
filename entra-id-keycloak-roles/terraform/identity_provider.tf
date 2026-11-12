resource "keycloak_oidc_identity_provider" "entra" {
  for_each = local.variants

  realm        = keycloak_realm.lab[each.key].id
  alias        = "entra"
  display_name = "Entra ID (lab stand-in)"

  authorization_url  = "${var.entra_public_url}/${var.tenant_id}/oauth2/v2.0/authorize"
  token_url          = "${var.entra_internal_url}/${var.tenant_id}/oauth2/v2.0/token"
  jwks_url           = "${var.entra_internal_url}/${var.tenant_id}/discovery/v2.0/keys"
  issuer             = "${var.entra_public_url}/${var.tenant_id}/v2.0"
  validate_signature = true
  client_id          = each.value.client_id
  client_secret      = var.app_secrets[each.key]
  default_scopes     = "openid profile email"

  # Entra ID's userinfo endpoint is Microsoft Graph and returns fewer claims than the ID
  # token: no groups, no roles. Keycloak reads everything from the ID token instead.
  disable_user_info = true

  # Forward login_hint to Entra ID, so scenarios.sh can say who signs in.
  login_hint = "true"

  sync_mode = each.value.sync_mode

  # Lab only, for diagnosis: keep Entra ID's token response and let new users read it
  # through the broker token endpoint. The provider stores tokens unless you say otherwise.
  store_token                   = true
  add_read_token_role_on_create = true

  extra_config = {
    clientAuthMethod = "client_secret_post"
  }
}

# The mapper behind every result in this lab: one claim value becomes one realm role.
resource "keycloak_attribute_to_role_identity_provider_mapper" "inventory_manager" {
  for_each = local.variants

  realm                   = keycloak_realm.lab[each.key].id
  identity_provider_alias = keycloak_oidc_identity_provider.entra[each.key].alias
  name                    = "${each.value.claim_name} to inventory-manager"
  claim_name              = each.value.claim_name
  claim_value             = each.value.claim_value
  role                    = keycloak_role.inventory_manager[each.key].name

  extra_config = {
    syncMode = "INHERIT" # use the identity provider's sync mode
  }
}

# Optional: your own Entra ID tenant as a second identity provider, entra-real, in the
# app-roles realm, to compare a real ID token with the stand-in's. Created only when
# real_tenant_id is set; see "Check against your own tenant" in README.md.
resource "keycloak_oidc_identity_provider" "entra_real" {
  count = var.real_tenant_id == "" ? 0 : 1

  realm        = keycloak_realm.lab["app-roles"].id
  alias        = "entra-real"
  display_name = "Entra ID"

  authorization_url  = "https://login.microsoftonline.com/${var.real_tenant_id}/oauth2/v2.0/authorize"
  token_url          = "https://login.microsoftonline.com/${var.real_tenant_id}/oauth2/v2.0/token"
  jwks_url           = "https://login.microsoftonline.com/${var.real_tenant_id}/discovery/v2.0/keys"
  issuer             = "https://login.microsoftonline.com/${var.real_tenant_id}/v2.0"
  validate_signature = true
  client_id          = var.real_client_id
  client_secret      = var.real_client_secret
  default_scopes     = "openid profile email"
  disable_user_info  = true
  sync_mode          = "FORCE"

  # As for the stand-in: keep the token response so real-tenant.sh can show it.
  store_token                   = true
  add_read_token_role_on_create = true

  extra_config = {
    clientAuthMethod = "client_secret_post"
  }
}

resource "keycloak_attribute_to_role_identity_provider_mapper" "entra_real" {
  count = length(keycloak_oidc_identity_provider.entra_real)

  realm                   = keycloak_realm.lab["app-roles"].id
  identity_provider_alias = keycloak_oidc_identity_provider.entra_real[0].alias
  name                    = "roles to inventory-manager"
  claim_name              = "roles"
  claim_value             = "Inventory.Manage"
  role                    = keycloak_role.inventory_manager["app-roles"].name

  extra_config = {
    syncMode = "INHERIT"
  }
}

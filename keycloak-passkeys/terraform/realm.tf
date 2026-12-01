resource "keycloak_realm" "passkeys" {
  realm   = "passkeys"
  enabled = true

  # The passwordless policy is the one passkeys use. The two-factor "WebAuthn Policy" is for
  # WebAuthn as a second step after a password, which this lab doesn't use.
  web_authn_passwordless_policy {
    relying_party_entity_name = "iam-lab"
    # Set explicitly. Left blank, Keycloak takes the host of its base URL, and every passkey
    # is bound to whatever that was when it was registered.
    relying_party_id              = var.hostname
    user_verification_requirement = "required" # a PIN or biometric on every use
    discoverable_credential       = "required" # the passkey carries the user, no username needed
    passwordless_passkeys_enabled = true       # offer passkeys on the username/password form
  }
}

# Login events, so you can see what Keycloak records about each sign-in, including its address.
resource "keycloak_realm_events" "passkeys" {
  realm_id          = keycloak_realm.passkeys.id
  events_enabled    = true
  events_expiration = 86400
  events_listeners  = ["jboss-logging"] # keep Keycloak's default listener
}

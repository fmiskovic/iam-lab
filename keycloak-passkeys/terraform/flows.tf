# browser-network: passkeys count as MFA everywhere, a password alone counts only in the store.
#
#   Cookie                                         ALTERNATIVE
#   browser-network forms                          ALTERNATIVE
#     Username Password Form (offers passkeys)     REQUIRED
#     outside with a password                      CONDITIONAL
#       Condition - network zone (not internal)    REQUIRED
#       Condition - credential (no passkey used)   REQUIRED
#       outside one-time code                      CONDITIONAL
#         Condition - user configured              REQUIRED
#         OTP Form                                 REQUIRED
#       outside no second factor                   CONDITIONAL
#         Condition - sub-flow executed (not)      REQUIRED
#         Deny Access                              REQUIRED
#
# The order of the resources below is the order of the executions (priority).

resource "keycloak_authentication_flow" "network" {
  realm_id    = keycloak_realm.passkeys.id
  alias       = "browser-network"
  description = "Passkey anywhere; a password needs a second factor outside the store network"
}

resource "keycloak_authentication_execution" "cookie" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_flow.network.alias
  authenticator     = "auth-cookie"
  requirement       = "ALTERNATIVE"
  priority          = 10
}

resource "keycloak_authentication_subflow" "forms" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_flow.network.alias
  alias             = "browser-network forms"
  requirement       = "ALTERNATIVE"
  priority          = 20
}

# With passkeys enabled in the realm, this form also offers "Sign in with Passkey". A passkey
# sign-in completes this execution too, so the conditions below look at which credential was used.
resource "keycloak_authentication_execution" "username_password" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.forms.alias
  authenticator     = "auth-username-password-form"
  requirement       = "REQUIRED"
  priority          = 10
}

resource "keycloak_authentication_subflow" "outside" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.forms.alias
  alias             = "outside with a password"
  requirement       = "CONDITIONAL"
  priority          = 20
}

# The custom condition (keycloak/src). True when the request did NOT come through the store
# proxy, including when the header is missing: a path that forgets it asks for more, not less.
resource "keycloak_authentication_execution" "outside_network" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.outside.alias
  authenticator     = "conditional-network-zone"
  requirement       = "REQUIRED"
  priority          = 10
}

resource "keycloak_authentication_execution_config" "outside_network" {
  realm_id     = keycloak_realm.passkeys.id
  execution_id = keycloak_authentication_execution.outside_network.id
  alias        = "not from the store network"
  config = {
    header = "X-Network-Zone"
    zone   = "internal"
    negate = "true"
  }
}

# The same condition Keycloak adds to its built-in browser flow when passkeys are enabled:
# true when no passkey was used, so a passkey sign-in skips the second factor.
resource "keycloak_authentication_execution" "no_passkey" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.outside.alias
  authenticator     = "conditional-credential"
  requirement       = "REQUIRED"
  priority          = 20
}

resource "keycloak_authentication_execution_config" "no_passkey" {
  realm_id     = keycloak_realm.passkeys.id
  execution_id = keycloak_authentication_execution.no_passkey.id
  alias        = "no passkey used"
  config = {
    credentials = "webauthn-passwordless"
    included    = "false"
  }
}

resource "keycloak_authentication_subflow" "otp" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.outside.alias
  alias             = "outside one-time code"
  requirement       = "CONDITIONAL"
  priority          = 30
}

resource "keycloak_authentication_execution" "otp_configured" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.otp.alias
  authenticator     = "conditional-user-configured"
  requirement       = "REQUIRED"
  priority          = 10
}

resource "keycloak_authentication_execution" "otp_form" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.otp.alias
  authenticator     = "auth-otp-form"
  requirement       = "REQUIRED"
  priority          = 20
}

# Without a one-time code to ask for, deny, instead of letting the password through.
resource "keycloak_authentication_subflow" "deny" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.outside.alias
  alias             = "outside no second factor"
  requirement       = "CONDITIONAL"
  priority          = 40
}

resource "keycloak_authentication_execution" "otp_not_executed" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.deny.alias
  authenticator     = "conditional-sub-flow-executed"
  requirement       = "REQUIRED"
  priority          = 10
}

resource "keycloak_authentication_execution_config" "otp_not_executed" {
  realm_id     = keycloak_realm.passkeys.id
  execution_id = keycloak_authentication_execution.otp_not_executed.id
  alias        = "no one-time code asked"
  config = {
    flow_to_check = keycloak_authentication_subflow.otp.alias
    check_result  = "not-executed"
  }
}

resource "keycloak_authentication_execution" "deny" {
  realm_id          = keycloak_realm.passkeys.id
  parent_flow_alias = keycloak_authentication_subflow.deny.alias
  authenticator     = "deny-access-authenticator"
  requirement       = "REQUIRED"
  priority          = 20
}

resource "keycloak_authentication_execution_config" "deny" {
  realm_id     = keycloak_realm.passkeys.id
  execution_id = keycloak_authentication_execution.deny.id
  alias        = "outside needs a passkey or a one-time code"
  config = {
    denyErrorMessage = "Outside the store, sign in with a passkey or a one-time code."
  }
}

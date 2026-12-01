# Anna and Ben start with a password only. scenarios.mjs gives Anna the required actions to set
# up a one-time code and a passkey at her first sign-in, in the store. Ben never sets up either.
# Credentials and required actions are per-user state, so the script resets them; Terraform
# doesn't manage them.
resource "keycloak_user" "lab" {
  for_each = { anna = "Anna", ben = "Ben" }

  realm_id   = keycloak_realm.passkeys.id
  username   = each.key
  first_name = each.value
  last_name  = "Lab"
  email      = "${each.key}@iamlab.example"

  email_verified = true

  initial_password {
    value     = var.passwords[each.key]
    temporary = false
  }

  lifecycle {
    ignore_changes = [required_actions]
  }
}

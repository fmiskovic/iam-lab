# Four realms, each brokering the same Entra ID tenant through its own app registration.
# They differ only in how the Entra ID sign-in becomes the realm role inventory-manager:
# which claim the mapper reads, and when the mapper runs (sync mode).
locals {
  variants = {
    "groups-import" = {
      client_id   = "67fc640b-24ea-4efd-9802-eaa3b190a1de"
      claim_name  = "groups"
      claim_value = var.inventory_managers_group_id
      sync_mode   = "IMPORT" # mappers run only when Keycloak creates the user
    }
    "groups-default" = {
      client_id   = "75d5f11b-0b8d-4738-9478-64917ee75c4e"
      claim_name  = "groups"
      claim_value = var.inventory_managers_group_id
      sync_mode   = null # not set: the provider's default, LEGACY
    }
    "groups-force" = {
      client_id   = "86f7ae1e-46cb-48b5-a61a-4d8d1aaff10e"
      claim_name  = "groups"
      claim_value = var.inventory_managers_group_id
      sync_mode   = "FORCE" # mappers run at every sign-in through Entra ID
    }
    "app-roles" = {
      client_id   = "993af0ba-2d7c-4c7e-bba4-97cf98477f99"
      claim_name  = "roles"
      claim_value = "Inventory.Manage"
      sync_mode   = "FORCE"
    }
  }
}

resource "keycloak_realm" "lab" {
  for_each = local.variants

  realm   = each.key
  enabled = true
}

resource "keycloak_role" "inventory_manager" {
  for_each = local.variants

  realm_id    = keycloak_realm.lab[each.key].id
  name        = "inventory-manager"
  description = "Granted from Entra ID by the identity provider mapper"
}

# Login and admin events, so you can see what Keycloak records about a sign-in, and what it
# doesn't: a mapper granting or removing a role leaves no event of its own.
resource "keycloak_realm_events" "lab" {
  for_each = local.variants

  realm_id                     = keycloak_realm.lab[each.key].id
  events_enabled               = true
  events_expiration            = 86400
  admin_events_enabled         = true
  admin_events_details_enabled = true
  events_listeners             = ["jboss-logging"] # keep Keycloak's default listener
}

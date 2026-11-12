variable "keycloak_url" {
  description = "Base URL of the Keycloak server Terraform talks to."
  type        = string
  default     = "http://localhost:8080"
}

variable "admin_username" {
  description = "Keycloak admin user (master realm)."
  type        = string
  default     = "admin"
}

variable "admin_password" {
  description = "Password of the Keycloak admin user."
  type        = string
  sensitive   = true
  default     = "admin"
}

# With real Entra ID both URLs are https://login.microsoftonline.com. The stand-in has two:
# browsers reach it on localhost, Keycloak inside the Docker network.
variable "entra_public_url" {
  description = "Base URL of the Entra ID stand-in as browsers see it. Part of the issuer."
  type        = string
  default     = "http://localhost:8090"
}

variable "entra_internal_url" {
  description = "Base URL of the Entra ID stand-in as Keycloak sees it (token and keys endpoints)."
  type        = string
  default     = "http://entra:8080"
}

variable "tenant_id" {
  description = "Directory (tenant) ID."
  type        = string
  default     = "39119d9f-8874-466c-9bd5-5e6e876bb71e"
}

variable "inventory_managers_group_id" {
  description = "Object ID of the Entra ID group Inventory Managers. The groups claim carries IDs, not names."
  type        = string
  default     = "1dee50ea-d643-422f-b847-821f98094c55"
}

variable "app_secrets" {
  description = "Client secrets of the four app registrations. Fixed values keep the lab simple; never do this for real clients."
  type        = map(string)
  sensitive   = true
  default = {
    "groups-import"  = "groups-import-secret"
    "groups-default" = "groups-default-secret"
    "groups-force"   = "groups-force-secret"
    "app-roles"      = "app-roles-secret"
  }
}

variable "portal_secret" {
  description = "Client secret of the portal client that scenarios.sh signs in through."
  type        = string
  sensitive   = true
  default     = "portal-secret"
}

# Optional: your own Entra ID tenant, for the check in README.md. Leave empty to skip.
variable "real_tenant_id" {
  description = "Directory (tenant) ID of your own Entra ID tenant. Empty: no entra-real identity provider."
  type        = string
  default     = ""
}

variable "real_client_id" {
  description = "Application (client) ID of the app registration in your tenant."
  type        = string
  default     = ""
}

variable "real_client_secret" {
  description = "Client secret of that app registration."
  type        = string
  sensitive   = true
  default     = ""
}

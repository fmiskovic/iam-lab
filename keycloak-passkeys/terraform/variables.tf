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

variable "hostname" {
  description = "Keycloak's public hostname, the same on the store and the internet path. Passkeys are bound to it."
  type        = string
  default     = "sso.lab"
}

variable "redirect_uri" {
  description = "Where Keycloak sends the browser after sign-in. Nothing listens there: the scripted browser intercepts it."
  type        = string
  default     = "https://app.lab/callback"
}

variable "client_secret" {
  description = "Secret of both portal clients. A fixed value keeps the lab simple; never do this for real clients."
  type        = string
  sensitive   = true
  default     = "portal-secret"
}

variable "passwords" {
  description = "Initial passwords of the lab users."
  type        = map(string)
  sensitive   = true
  default = {
    anna = "anna-password"
    ben  = "ben-password"
  }
}

variable "registry_token" {
  sensitive = true
  ephemeral = true
}

resource "homegrown_registry" "github" {
  project  = "shop"
  host     = "ghcr.io"
  user     = "acme"
  password = var.registry_token
}

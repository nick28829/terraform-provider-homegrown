variable "db_password" {
  sensitive = true
  ephemeral = true
}

resource "homegrown_secret" "db" {
  project  = "shop"
  name     = "db-password"
  value    = var.db_password
  revision = "1"
}

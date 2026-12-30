resource "homegrown_app" "shop" {
  project  = "shop"
  name     = "web"
  image    = "ghcr.io/acme/shop:1.4.2"
  replicas = 2
  port     = 8080
  health   = "/health"
  domains  = ["shop.example.com"]
  env      = { MODE = "live" }
  secrets  = { DB_PASSWORD = homegrown_secret.db.name }
}

resource "homegrown_app" "backup" {
  project  = "shop"
  name     = "backup"
  image    = "ghcr.io/acme/backup:1"
  schedule = "30 2 * * *"
}

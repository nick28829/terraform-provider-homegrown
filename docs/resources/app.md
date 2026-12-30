---
page_title: "homegrown_app"
---

# Resource homegrown_app

Containers of an image that the garden keeps running, or a task that runs on a schedule. A new version that does not work is undone by the garden.

## Example

```terraform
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
```

## Attributes

- `image` (required): For example `nginx:1.29` or `ghcr.io/acme/shop:1.4.2`. The garden finds out which content the tag has when something about the app changes.
- `name` (required): Name of the app. Others in the project reach it at `NAME.internal`.
- `command` (optional): Runs instead of the image's own command.
- `cpu` (optional): Limit for each container in thousandths of a core.
- `domains` (optional): Where the internet reaches the app, with HTTPS.
- `env` (optional): Variables. Use `secrets` for passwords and keys.
- `health` (optional): Path that answers when the app works, for example `/health`.
- `memory` (optional): Memory for each container in MB. The default is 256.
- `port` (optional): Port that the app listens on.
- `project` (optional): Project it belongs to. The default is `default`.
- `replicas` (optional): How many containers run. The default is 1.
- `schedule` (optional): Makes it a task that ends by itself: `hourly`, `daily`, `weekly`, `manual`, or times in UTC like cron, for example `30 2 * * *`.
- `secrets` (optional): Variables with the value of a secret. The keys are the variables, and the values are the names of secrets.
- `timeout` (optional): Minutes that a task may take. The default is 60.
- `volumes` (optional): Data that stays when containers are replaced. The keys are names, and the values are paths in the container. A volume is on one server and has no backup yet. Deleting the app keeps it.
- `wait` (optional): Whether to wait until the containers work, for up to 5 minutes. The default is true.

## Import

```shell
tofu import homegrown_app.example shop/name
```

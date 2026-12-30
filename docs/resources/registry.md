---
page_title: "homegrown_registry"
---

# Resource homegrown_registry

The login for private images of a registry.

## Example

```terraform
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
```

## Attributes

- `host` (required): For example `ghcr.io`.
- `password` (required, never stored): Password or token. It is only sent to the garden.
- `user` (required): Name to sign in with.
- `project` (optional): Project it belongs to. The default is `default`.
- `revision` (optional): Change this, for example by counting up, to send the value again. OpenTofu does not store the value and cannot see that it changed.

## Import

```shell
tofu import homegrown_registry.example shop/ghcr.io
```

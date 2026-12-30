---
page_title: "homegrown_secret"
---

# Resource homegrown_secret

A password or key for apps. The garden stores it encrypted, and it never becomes a part of OpenTofu's state.

## Example

```terraform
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
```

## Attributes

- `name` (required): Name of the secret.
- `value` (required, never stored): The value. It is only sent to the garden.
- `project` (optional): Project it belongs to. The default is `default`.
- `revision` (optional): Change this, for example by counting up, to send the value again. OpenTofu does not store the value and cannot see that it changed.

## Import

```shell
tofu import homegrown_secret.example shop/name
```

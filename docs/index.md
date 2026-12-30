---
page_title: "Homegrown provider"
---

# Homegrown provider

Manages apps and their surroundings in a [Homegrown](https://homegrown-cloud.tech) garden, a private cloud on your own servers.

## Example

```terraform
terraform {
  required_providers {
    homegrown = { source = "nick28829/homegrown" }
  }
}

# Uses HOMEGROWN_TOKEN, or the session of "homegrown login".
provider "homegrown" {}
```

## Attributes

- `token` (optional, sensitive): Machine token of a project, from `homegrown machine add`. Without it, the provider uses the environment variable `HOMEGROWN_TOKEN`, or the session of `homegrown login`. A machine token cannot manage projects and gateways. An operator's session can.


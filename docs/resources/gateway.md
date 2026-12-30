---
page_title: "homegrown_gateway"
---

# Resource homegrown_gateway

Lets a server accept traffic from the internet on ports 80 and 443. Certificates come from Let's Encrypt. By using a gateway you accept its [terms](https://letsencrypt.org/repository/). This needs an operator's session, a machine token is not enough.

## Example

```terraform
resource "homegrown_gateway" "first" {
  server = "server-1"
}
```

## Attributes

- `server` (required): Name of the server.

## Import

```shell
tofu import homegrown_gateway.example server-1
```

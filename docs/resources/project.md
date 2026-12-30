---
page_title: "homegrown_project"
---

# Resource homegrown_project

Apps reach each other only within a project, and people get roles in it. This needs an operator's session, a machine token is not enough.

## Example

```terraform
resource "homegrown_project" "shop" {
  name    = "shop"
  members = { ada = "admin", linus = "developer" }
}
```

## Attributes

- `name` (required): Name of the project.
- `members` (optional): Roles by name of the user: `viewer`, `developer` or `admin`. Others are removed from the project. The users must exist.

## Import

```shell
tofu import homegrown_project.example shop
```

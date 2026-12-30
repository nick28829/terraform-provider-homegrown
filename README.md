# OpenTofu provider for Homegrown

Describes the apps, tasks, secrets, projects and gateways of a [Homegrown](https://homegrown-cloud.tech) garden as code. It works with OpenTofu and Terraform from version 1.11, because passwords never become a part of the state.

It is not in the registry yet. Until then, build it with `make build` and add this to `~/.tofurc`:

```hcl
provider_installation {
  dev_overrides { "nick28829/homegrown" = "/path/to/this/folder" }
  direct {}
}
```

Sign in with `homegrown login`, or create a token for CI with `homegrown machine add` and set it as `HOMEGROWN_TOKEN`. Then see the [documentation](docs/index.md) and the [examples](examples).

## Development

`make setup` once, then `make test` and `make lint`. Commit messages follow [Conventional Commits](https://www.conventionalcommits.org), because the release notes come from them. `make docs` writes the documentation from the schemas.

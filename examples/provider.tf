terraform {
  required_providers {
    homegrown = { source = "nick28829/homegrown" }
  }
}

# Uses HOMEGROWN_TOKEN, or the session of "homegrown login".
provider "homegrown" {}

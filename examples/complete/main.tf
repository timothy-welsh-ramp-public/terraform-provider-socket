terraform {
  required_providers {
    socket = {
      source = "timothy-welsh-ramp-public/socket"
    }
  }
}

# Set SOCKET_API_TOKEN in the environment.
provider "socket" {}

resource "socket_security_policy" "organization" {
  organization = "example-org"
  default      = "default"

  # This is the COMPLETE set of custom rules. Omitted overrides are removed.
  rules = {
    criticalCVE    = "error"
    installScripts = "warn"
  }
}

resource "socket_license_policy" "organization" {
  organization = "example-org"
  allow        = ["MIT", "Apache-2.0"]
  warn         = ["GPL-3.0-only"]
  monitor      = []
  options      = ["toplevelOnly"]
}

resource "socket_repository" "service" {
  organization   = "example-org"
  slug           = "payments-api"
  name           = "Payments API"
  description    = "Payments service"
  homepage       = "https://github.com/example-org/payments-api"
  visibility     = "private"
  archived       = false
  default_branch = "main"
  workspace      = "services"
}

resource "socket_repository_label" "production" {
  organization = "example-org"
  name         = "production"

  # Socket repository UUIDs, not source repository names or Socket slugs.
  repository_ids = [socket_repository.service.id]
}

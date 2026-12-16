resource "socket_license_policy" "organization" {
  organization = "example-org"
  allow        = ["MIT", "Apache-2.0"]
  warn         = ["GPL-3.0-only"]
  monitor      = []
  options      = ["toplevelOnly"]
}

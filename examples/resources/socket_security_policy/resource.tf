resource "socket_security_policy" "organization" {
  organization = "example-org"
  default      = "medium"

  # This is the COMPLETE set of custom rules. Omitted overrides are removed.
  rules = {
    criticalCVE    = "error"
    installScripts = "warn"
  }
}

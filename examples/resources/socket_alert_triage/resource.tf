resource "socket_alert_triage" "exception" {
  organization    = "example-org"
  package_type    = "npm"
  package_name    = "example-package"
  package_version = "1.*"
  alert_type      = "highCVE"
  state           = "warn"
  note            = "Temporary exception while upgrading."
}

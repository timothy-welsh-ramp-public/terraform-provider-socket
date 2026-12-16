data "socket_license_policy" "organization" {
  organization = "example-org"
}

output "allowed_licenses" {
  value = data.socket_license_policy.organization.allow
}

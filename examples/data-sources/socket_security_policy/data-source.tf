data "socket_security_policy" "organization" {
  organization = "example-org"
}

output "security_rules" {
  value = data.socket_security_policy.organization.rules
}

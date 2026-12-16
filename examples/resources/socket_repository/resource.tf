resource "socket_repository" "service" {
  organization   = "example-org"
  name           = "Payments API"
  description    = "Payments service"
  homepage       = "https://github.com/example-org/payments-api"
  visibility     = "private"
  archived       = false
  default_branch = "main"
  workspace      = "services"
}

data "socket_repository" "service" {
  organization = "example-org"
  slug         = "payments-api"
}

output "repository_id" {
  value = data.socket_repository.service.id
}

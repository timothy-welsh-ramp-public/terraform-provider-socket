resource "socket_repository_label" "production" {
  organization = "example-org"
  name         = "production"

  # Socket repository UUIDs, not source repository names or Socket slugs.
  repository_ids = [socket_repository.service.id]
}

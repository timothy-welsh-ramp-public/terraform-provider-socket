data "socket_repository_label" "production" {
  organization = "example-org"
  label_id     = "1234"
}

output "repository_ids" {
  value = data.socket_repository_label.production.repository_ids
}

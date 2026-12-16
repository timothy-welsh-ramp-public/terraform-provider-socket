terraform {
  required_providers {
    socket = {
      source = "timothy-welsh-ramp-public/socket"
    }
  }
}

# Set SOCKET_API_TOKEN in the environment.
provider "socket" {}

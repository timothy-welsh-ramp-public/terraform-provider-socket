package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/provider"
)

var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "Run with debugger support")
	flag.Parse()
	if err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/timothy-welsh-ramp-public/socket", Debug: *debug,
	}); err != nil {
		log.Fatal(err)
	}
}

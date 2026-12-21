package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestProviderSchema(t *testing.T) {
	server := providerserver.NewProtocol6(New("test")())()
	response, err := server.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range response.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatal(d.Summary, d.Detail)
		}
	}
	for _, name := range []string{"socket_security_policy", "socket_license_policy", "socket_repository", "socket_repository_label", "socket_alert_triage"} {
		if response.DataSourceSchemas[name] == nil {
			t.Errorf("missing data source %s", name)
		}
		if response.ResourceSchemas[name] == nil {
			t.Errorf("missing resource %s", name)
		}
	}
	if len(response.DataSourceSchemas) != 5 {
		t.Fatalf("unexpected data sources %v", response.DataSourceSchemas)
	}
	if len(response.ResourceSchemas) != 5 {
		t.Fatalf("unexpected resources %v", response.ResourceSchemas)
	}
}

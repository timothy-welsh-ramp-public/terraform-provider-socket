package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

type dataSourceBase struct{ data *services }

func (d *dataSourceBase) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(*services)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected Socket services, got %T", req.ProviderData))
		return
	}
	d.data = data
}

func dataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"organization": schema.StringAttribute{Required: true, Description: "Socket organization slug.", Validators: identifierValidators()},
		"id":           schema.StringAttribute{Computed: true, Description: "Identifier of the existing Socket object."},
	}
}

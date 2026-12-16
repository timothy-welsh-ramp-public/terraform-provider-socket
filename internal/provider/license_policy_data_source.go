package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type licensePolicyDataSource struct{ dataSourceBase }

func (*licensePolicyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_license_policy"
}
func (*licensePolicyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := dataSourceAttributes()
	for key, description := range map[string]string{
		"allow":   "Allowed license identifiers, classes, or package URLs.",
		"warn":    "License identifiers, classes, or package URLs that produce warnings.",
		"monitor": "License identifiers, classes, or package URLs being monitored.",
		"options": "Current Socket license policy options.",
	} {
		attrs[key] = schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: description}
	}
	resp.Schema = schema.Schema{Description: "Reads an existing license policy without managing it. Uses the license-policy view; computed deny entries are excluded. An unconfigured policy or unsupported API generation returns an error.", Attributes: attrs}
}
func (d *licensePolicyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m licensePolicyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.policies.ReadLicense(ctx, m.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read license policy", err.Error())
		return
	}
	m.ID = m.Organization
	m.Allow = stringSet(p.Allow)
	m.Warn = stringSet(p.Warn)
	m.Monitor = stringSet(p.Monitor)
	m.Options = stringSet(p.Options)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

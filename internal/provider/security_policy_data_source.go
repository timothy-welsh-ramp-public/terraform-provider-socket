package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type securityPolicyDataSource struct{ dataSourceBase }

func (*securityPolicyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_policy"
}
func (*securityPolicyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := dataSourceAttributes()
	attrs["default"] = schema.StringAttribute{Computed: true, Description: "Current security baseline: low, medium, or high."}
	attrs["rules"] = schema.MapAttribute{Computed: true, ElementType: types.StringType, Description: "Custom alert type overrides and their actions. Inherited rules are excluded."}
	resp.Schema = schema.Schema{Description: "Reads the organization's security baseline and custom rules without managing or modifying its policy.", Attributes: attrs}
}
func (d *securityPolicyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m securityPolicyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.policies.ReadSecurity(ctx, m.Organization.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read security policy", err.Error())
		return
	}
	m.ID = m.Organization
	m.Default = types.StringValue(p.Default)
	values := map[string]attr.Value{}
	for k, v := range p.Rules {
		values[k] = types.StringValue(v.Action)
	}
	m.Rules = types.MapValueMust(types.StringType, values)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

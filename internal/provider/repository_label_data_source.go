package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type labelDataSource struct{ dataSourceBase }
type labelDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	LabelID       types.String `tfsdk:"label_id"`
	Organization  types.String `tfsdk:"organization"`
	Name          types.String `tfsdk:"name"`
	RepositoryIDs types.Set    `tfsdk:"repository_ids"`
}

func (*labelDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_label"
}
func (*labelDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := dataSourceAttributes()
	attrs["label_id"] = schema.StringAttribute{Required: true, Description: "Socket repository label ID.", Validators: identifierValidators()}
	attrs["name"] = schema.StringAttribute{Computed: true, Description: "Repository label name."}
	attrs["repository_ids"] = schema.SetAttribute{Computed: true, ElementType: types.StringType, Description: "Socket repository UUIDs associated with this label."}
	resp.Schema = schema.Schema{Description: "Looks up an existing repository label by organization and label ID. Reads its name and membership without managing either. A missing label returns an error.", Attributes: attrs}
}
func (d *labelDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m labelDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.client.ReadLabel(ctx, m.Organization.ValueString(), m.LabelID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read repository label", err.Error())
		return
	}
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.RepositoryIDs = stringSet(p.RepositoryIDs)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

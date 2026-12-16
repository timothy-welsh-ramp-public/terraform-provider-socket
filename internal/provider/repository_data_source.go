package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
)

type repositoryDataSource struct{ dataSourceBase }

func (*repositoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}
func (*repositoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := dataSourceAttributes()
	attrs["slug"] = schema.StringAttribute{Required: true, Description: "Current Socket repository slug. Renaming a repository changes its slug.", Validators: identifierValidators()}
	for key, description := range map[string]string{
		"name": "Repository display name.", "description": "Repository description.",
		"homepage": "Repository homepage URL.", "visibility": "Repository visibility: private or public.",
		"default_branch": "Default branch name.", "workspace": "Repository workspace.",
	} {
		attrs[key] = schema.StringAttribute{Computed: true, Description: description}
	}
	attrs["archived"] = schema.BoolAttribute{Computed: true, Description: "Whether the repository is archived."}
	resp.Schema = schema.Schema{Description: "Looks up an existing Socket repository by organization and current slug. Reads metadata without managing the repository. A missing repository returns an error.", Attributes: attrs}
}
func (d *repositoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m repositoryModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.client.ReadRepository(ctx, m.Organization.ValueString(), m.Slug.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read repository", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

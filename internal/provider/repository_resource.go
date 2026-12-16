package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/socket"
)

type repositoryResource struct{ resourceBase }
type repositoryModel struct {
	ID            types.String `tfsdk:"id"`
	Organization  types.String `tfsdk:"organization"`
	Slug          types.String `tfsdk:"slug"`
	Name          types.String `tfsdk:"name"`
	Description   types.String `tfsdk:"description"`
	Homepage      types.String `tfsdk:"homepage"`
	Visibility    types.String `tfsdk:"visibility"`
	Archived      types.Bool   `tfsdk:"archived"`
	DefaultBranch types.String `tfsdk:"default_branch"`
	Workspace     types.String `tfsdk:"workspace"`
}

func (*repositoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}
func (*repositoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": idAttribute(), "organization": organizationAttribute(),
		"slug":       schema.StringAttribute{Computed: true, Description: "Current Socket repository slug, derived from the name. Socket changes this value when the repository is renamed."},
		"name":       schema.StringAttribute{Required: true, Description: "Repository display name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"visibility": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("private"), Description: "Repository visibility: private or public.", Validators: []validator.String{stringvalidator.OneOf("private", "public")}},
		"archived":   schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Whether the repository is archived."},
	}
	for k, v := range map[string]struct{ value, desc string }{
		"description": {"", "Repository description."}, "homepage": {"", "Repository homepage URL."}, "default_branch": {"main", "Default branch name."}, "workspace": {"", "Repository workspace."},
	} {
		attrs[k] = schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(v.value), Description: v.desc}
	}
	resp.Schema = schema.Schema{Description: "Manages a repository in Socket. Destroy removes it from Socket; scans may recreate it. The source repository is unaffected.", Attributes: attrs}
}
func (m *repositoryModel) api() socket.Repository {
	description, homepage, branch := m.Description.ValueString(), m.Homepage.ValueString(), m.DefaultBranch.ValueString()
	return socket.Repository{Name: m.Name.ValueString(), Description: &description, Homepage: &homepage, Visibility: m.Visibility.ValueString(), Archived: m.Archived.ValueBool(), DefaultBranch: &branch, Workspace: m.Workspace.ValueString()}
}
func valueOrEmpty(p *string) types.String {
	if p == nil {
		return types.StringValue("")
	}
	return types.StringValue(*p)
}
func (m *repositoryModel) load(p socket.Repository) {
	m.ID = types.StringValue(p.ID)
	m.Slug = types.StringValue(p.Slug)
	m.Name = types.StringValue(p.Name)
	m.Description = valueOrEmpty(p.Description)
	m.Homepage = valueOrEmpty(p.Homepage)
	m.Visibility = types.StringValue(p.Visibility)
	m.Archived = types.BoolValue(p.Archived)
	m.DefaultBranch = valueOrEmpty(p.DefaultBranch)
	m.Workspace = types.StringValue(p.Workspace)
}
func (r *repositoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m repositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.SaveRepository(ctx, m.Organization.ValueString(), "", m.api())
	if err != nil {
		resp.Diagnostics.AddError("Unable to create repository", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *repositoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m repositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.ReadRepository(ctx, m.Organization.ValueString(), m.Slug.ValueString())
	if socket.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read repository", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *repositoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m repositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The planned computed slug is unknown during a rename. Address the existing
	// repository using its prior slug, then save the new slug from the response.
	var before repositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &before)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.SaveRepository(ctx, m.Organization.ValueString(), before.Slug.ValueString(), m.api())
	if err != nil {
		resp.Diagnostics.AddError("Unable to update repository", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *repositoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m repositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.DeleteRepository(ctx, m.Organization.ValueString(), m.Slug.ValueString()); err != nil && !socket.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete repository", err.Error())
	}
}
func (*repositoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importPair(ctx, req, resp, "slug")
}

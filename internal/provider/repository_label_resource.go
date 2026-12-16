package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/socket"
)

type labelResource struct{ resourceBase }
type labelModel struct {
	ID            types.String `tfsdk:"id"`
	Organization  types.String `tfsdk:"organization"`
	Name          types.String `tfsdk:"name"`
	RepositoryIDs types.Set    `tfsdk:"repository_ids"`
}

func (*labelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_label"
}
func (*labelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages a repository label and its complete repository membership. Membership changes can affect any policies scoped by the label.", Attributes: map[string]schema.Attribute{
		"id": idAttribute(), "organization": organizationAttribute(),
		"name":           schema.StringAttribute{Required: true, Description: "Label name.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
		"repository_ids": schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Default: setdefault.StaticValue(stringSet(nil)), Description: "Authoritative set of Socket repository IDs associated with this label. Defaults to no repositories. IDs differ from repository slugs.", Validators: []validator.Set{setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))}},
	}}
}
func (m *labelModel) load(p socket.Label) {
	m.ID = types.StringValue(p.ID)
	m.Name = types.StringValue(p.Name)
	m.RepositoryIDs = stringSet(p.RepositoryIDs)
}
func (r *labelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m labelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ids := []string{}
	resp.Diagnostics.Append(m.RepositoryIDs.ElementsAs(ctx, &ids, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.SaveLabel(ctx, m.Organization.ValueString(), "", m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to create label", err.Error())
		return
	}
	m.load(p)
	// Preserve the newly created label's identity if a membership request fails.
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.ReplaceLabelRepositories(ctx, m.Organization.ValueString(), p.ID, p.RepositoryIDs, ids); err != nil {
		resp.Diagnostics.AddError("Label created but membership update failed", err.Error()+". Refresh and apply again to reconcile membership.")
		return
	}
	m.RepositoryIDs = stringSet(ids)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *labelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m labelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.ReadLabel(ctx, m.Organization.ValueString(), m.ID.ValueString())
	if socket.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read label", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *labelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m labelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ids := []string{}
	resp.Diagnostics.Append(m.RepositoryIDs.ElementsAs(ctx, &ids, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Fetch the current membership to reconcile drift since the plan was made.
	before, err := r.data.client.ReadLabel(ctx, m.Organization.ValueString(), m.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read label before update", err.Error())
		return
	}
	p, err := r.data.client.SaveLabel(ctx, m.Organization.ValueString(), m.ID.ValueString(), m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to update label", err.Error())
		return
	}
	if err := r.data.client.ReplaceLabelRepositories(ctx, m.Organization.ValueString(), m.ID.ValueString(), before.RepositoryIDs, ids); err != nil {
		resp.Diagnostics.AddError("Unable to update label membership", err.Error()+". Refresh and apply again to reconcile membership.")
		return
	}
	m.load(p)
	m.RepositoryIDs = stringSet(ids)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *labelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m labelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.DeleteLabel(ctx, m.Organization.ValueString(), m.ID.ValueString()); err != nil && !socket.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete label", err.Error())
	}
}
func (*labelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importPair(ctx, req, resp, "id")
}

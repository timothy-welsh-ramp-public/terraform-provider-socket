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
	"reflect"
)

type alertTriageResource struct{ resourceBase }
type alertTriageModel struct {
	ID               types.String `tfsdk:"id"`
	Organization     types.String `tfsdk:"organization"`
	PackageType      types.String `tfsdk:"package_type"`
	PackageNamespace types.String `tfsdk:"package_namespace"`
	PackageName      types.String `tfsdk:"package_name"`
	PackageVersion   types.String `tfsdk:"package_version"`
	AlertKey         types.String `tfsdk:"alert_key"`
	AlertType        types.String `tfsdk:"alert_type"`
	FixAvailable     types.String `tfsdk:"fix_available"`
	PatchAvailable   types.String `tfsdk:"patch_available"`
	KEVs             types.String `tfsdk:"kevs"`
	CVEOrGHSAID      types.String `tfsdk:"cve_or_ghsa_id"`
	Reachability     types.String `tfsdk:"reachability"`
	CVSSScoreCmp     types.String `tfsdk:"cvss_score_cmp"`
	Note             types.String `tfsdk:"note"`
	State            types.String `tfsdk:"state"`
	Force            types.Bool   `tfsdk:"force"`
}

func (*alertTriageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_triage"
}
func (*alertTriageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id":           idAttribute(),
		"organization": organizationAttribute(),
		"state":        schema.StringAttribute{Required: true, Description: "Triage action: block, ignore, inherit, monitor, or warn.", Validators: []validator.String{stringvalidator.OneOf("block", "ignore", "inherit", "monitor", "warn")}},
		"note":         schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString(""), Description: "Explanation for the triage action."},
		"force":        schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(false), Description: "Permit broad writes through the API force parameter. Set explicitly when a rule lacks a specific alert key or granular package filters. This is a local write control, not a server setting."},
	}
	attrs["package_type"] = schema.StringAttribute{Optional: true, Description: "Package ecosystem, for example npm or pypi. Null or * matches any ecosystem."}
	attrs["package_namespace"] = schema.StringAttribute{Optional: true, Description: "Package namespace or scope. Null or * is a wildcard; an empty string is preserved for unscoped packages."}
	attrs["package_name"] = schema.StringAttribute{Optional: true, Description: "Package name. Null or * matches any name."}
	attrs["package_version"] = schema.StringAttribute{Optional: true, Description: "Package version; a trailing * matches a version prefix. Null matches any version."}
	attrs["alert_key"] = schema.StringAttribute{Optional: true, Description: "Specific alert key. Null matches any key."}
	attrs["alert_type"] = schema.StringAttribute{Optional: true, Description: "Alert type, for example criticalCVE. Null matches any alert type."}
	attrs["fix_available"] = schema.StringAttribute{Optional: true, Description: "Match fix availability: available, unavailable, or * for any.", Computed: true, Default: stringdefault.StaticString("*"), Validators: []validator.String{stringvalidator.OneOf("available", "unavailable", "*")}}
	attrs["patch_available"] = schema.StringAttribute{Optional: true, Description: "Match paid Socket Patches access: available, unavailable, or * for any.", Computed: true, Default: stringdefault.StaticString("*"), Validators: []validator.String{stringvalidator.OneOf("available", "unavailable", "*")}}
	attrs["kevs"] = schema.StringAttribute{Optional: true, Description: "Match CISA KEV status: exist, none, or * for any.", Computed: true, Default: stringdefault.StaticString("*"), Validators: []validator.String{stringvalidator.OneOf("exist", "none", "*")}}
	attrs["cve_or_ghsa_id"] = schema.StringAttribute{Optional: true, Description: "CVE or GHSA identifier. Null matches any identifier."}
	attrs["reachability"] = schema.StringAttribute{Optional: true, Description: "Match reachable, unreachable, other, or * for any.", Computed: true, Default: stringdefault.StaticString("*"), Validators: []validator.String{stringvalidator.OneOf("reachable", "unreachable", "other", "*")}}
	attrs["cvss_score_cmp"] = schema.StringAttribute{Optional: true, Description: "CVSS comparison, for example >=7.5. Null applies no comparison."}
	resp.Schema = schema.Schema{Description: "Manages one organization alert-triage rule from the dashboard triage settings. Imports use organization/uuid. Updates and deletes affect only this UUID, preserving other triage entries.", Attributes: attrs}
}
func (m *alertTriageModel) load(p socket.AlertTriage) {
	m.ID = types.StringValue(p.ID)
	m.State = types.StringValue(p.State)
	m.Note = types.StringValue(p.Note)
	m.PackageType = triageString(p.PackageType)
	m.PackageNamespace = triageString(p.PackageNamespace)
	m.PackageName = triageString(p.PackageName)
	m.PackageVersion = triageString(p.PackageVersion)
	m.AlertKey = triageString(p.AlertKey)
	m.AlertType = triageString(p.AlertType)
	m.FixAvailable = types.StringValue(triageWildcard(p.FixAvailable))
	m.PatchAvailable = types.StringValue(triageWildcard(p.PatchAvailable))
	m.KEVs = types.StringValue(triageWildcard(p.KEVs))
	m.CVEOrGHSAID = triageString(p.CVEOrGHSAID)
	m.Reachability = types.StringValue(triageWildcard(p.Reachability))
	m.CVSSScoreCmp = triageString(p.CVSSScoreCmp)
	if m.Force.IsNull() || m.Force.IsUnknown() {
		m.Force = types.BoolValue(false)
	}
}
func (m alertTriageModel) payload() socket.AlertTriage {
	return socket.AlertTriage{ID: m.ID.ValueString(), State: m.State.ValueString(), Note: m.Note.ValueString(),
		PackageType:      triagePointer(m.PackageType),
		PackageNamespace: triagePointer(m.PackageNamespace),
		PackageName:      triagePointer(m.PackageName),
		PackageVersion:   triagePointer(m.PackageVersion),
		AlertKey:         triagePointer(m.AlertKey),
		AlertType:        triagePointer(m.AlertType),
		FixAvailable:     triagePointer(m.FixAvailable),
		PatchAvailable:   triagePointer(m.PatchAvailable),
		KEVs:             triagePointer(m.KEVs),
		CVEOrGHSAID:      triagePointer(m.CVEOrGHSAID),
		Reachability:     triagePointer(m.Reachability),
		CVSSScoreCmp:     triagePointer(m.CVSSScoreCmp)}
}
func (r *alertTriageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m alertTriageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.CreateAlertTriage(ctx, m.Organization.ValueString(), m.payload(), m.Force.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Unable to create alert triage", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *alertTriageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m alertTriageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.client.ReadAlertTriage(ctx, m.Organization.ValueString(), m.ID.ValueString())
	if socket.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read alert triage", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *alertTriageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m alertTriageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Changing only the local write control must not issue a policy write.
	var before alertTriageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &before)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if reflect.DeepEqual(before.payload(), m.payload()) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
		return
	}
	if err := r.data.client.SaveAlertTriage(ctx, m.Organization.ValueString(), m.payload(), m.Force.ValueBool()); err != nil {
		resp.Diagnostics.AddError("Unable to update alert triage", err.Error())
		return
	}
	p, err := r.data.client.ReadAlertTriage(ctx, m.Organization.ValueString(), m.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Alert triage updated but refresh failed", err.Error())
		return
	}
	m.load(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *alertTriageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m alertTriageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.data.client.DeleteAlertTriage(ctx, m.Organization.ValueString(), m.ID.ValueString()); err != nil && !socket.IsNotFound(err) {
		resp.Diagnostics.AddError("Unable to delete alert triage", err.Error())
	}
}
func (*alertTriageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importPair(ctx, req, resp, "id")
}
func triageString(v *string) types.String {
	if v == nil {
		return types.StringNull()
	}
	return types.StringValue(*v)
}
func triageWildcard(v *string) string {
	if v == nil {
		return "*"
	}
	return *v
}
func triagePointer(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

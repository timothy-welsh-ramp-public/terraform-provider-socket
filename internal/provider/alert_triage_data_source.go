package provider

import (
	"context"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type alertTriageDataSource struct{ dataSourceBase }

func (*alertTriageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_triage"
}
func (*alertTriageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attrs := dataSourceAttributes()
	attrs["id"] = schema.StringAttribute{Required: true, Description: "Existing alert-triage UUID.", Validators: identifierValidators()}
	attrs["state"] = schema.StringAttribute{Computed: true, Description: "Current triage action."}
	attrs["note"] = schema.StringAttribute{Computed: true, Description: "Explanation for the triage action."}
	attrs["package_type"] = schema.StringAttribute{Computed: true, Description: "Package ecosystem, for example npm or pypi. Null or * matches any ecosystem."}
	attrs["package_namespace"] = schema.StringAttribute{Computed: true, Description: "Package namespace or scope. Null or * is a wildcard; an empty string is preserved for unscoped packages."}
	attrs["package_name"] = schema.StringAttribute{Computed: true, Description: "Package name. Null or * matches any name."}
	attrs["package_version"] = schema.StringAttribute{Computed: true, Description: "Package version; a trailing * matches a version prefix. Null matches any version."}
	attrs["alert_key"] = schema.StringAttribute{Computed: true, Description: "Specific alert key. Null matches any key."}
	attrs["alert_type"] = schema.StringAttribute{Computed: true, Description: "Alert type, for example criticalCVE. Null matches any alert type."}
	attrs["fix_available"] = schema.StringAttribute{Computed: true, Description: "Match fix availability: available, unavailable, or * for any."}
	attrs["patch_available"] = schema.StringAttribute{Computed: true, Description: "Match paid Socket Patches access: available, unavailable, or * for any."}
	attrs["kevs"] = schema.StringAttribute{Computed: true, Description: "Match CISA KEV status: exist, none, or * for any."}
	attrs["cve_or_ghsa_id"] = schema.StringAttribute{Computed: true, Description: "CVE or GHSA identifier. Null matches any identifier."}
	attrs["reachability"] = schema.StringAttribute{Computed: true, Description: "Match reachable, unreachable, other, or * for any."}
	attrs["cvss_score_cmp"] = schema.StringAttribute{Computed: true, Description: "CVSS comparison, for example >=7.5. Null applies no comparison."}
	resp.Schema = schema.Schema{Description: "Reads one existing organization alert-triage rule by UUID without modifying it.", Attributes: attrs}
}
func (d *alertTriageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var org, id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("organization"), &org)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.client.ReadAlertTriage(ctx, org.ValueString(), id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read alert triage", err.Error())
		return
	}
	m := alertTriageModel{Organization: org}
	m.load(p)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), org)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), m.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("package_type"), m.PackageType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("package_namespace"), m.PackageNamespace)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("package_name"), m.PackageName)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("package_version"), m.PackageVersion)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("alert_key"), m.AlertKey)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("alert_type"), m.AlertType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("fix_available"), m.FixAvailable)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("patch_available"), m.PatchAvailable)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("kevs"), m.KEVs)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("cve_or_ghsa_id"), m.CVEOrGHSAID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("reachability"), m.Reachability)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("cvss_score_cmp"), m.CVSSScoreCmp)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("note"), m.Note)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("state"), m.State)...)
}

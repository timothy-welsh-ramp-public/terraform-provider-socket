package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/socket"
)

type licensePolicyResource struct{ resourceBase }
type licensePolicyModel struct {
	ID           types.String `tfsdk:"id"`
	Organization types.String `tfsdk:"organization"`
	Allow        types.Set    `tfsdk:"allow"`
	Warn         types.Set    `tfsdk:"warn"`
	Monitor      types.Set    `tfsdk:"monitor"`
	Options      types.Set    `tfsdk:"options"`
}

func (*licensePolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_license_policy"
}
func (*licensePolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{"id": idAttribute(), "organization": organizationAttribute()}
	for k, description := range map[string]string{
		"allow":   "Allowed license identifiers, license classes, or package URLs.",
		"warn":    "License identifiers, classes, or package URLs that produce warnings.",
		"monitor": "License identifiers, classes, or package URLs to monitor.",
		"options": "Socket license policy options, for example toplevelOnly or applyToUnidentified.",
	} {
		attrs[k] = schema.SetAttribute{Optional: true, Computed: true, ElementType: types.StringType, Default: setdefault.StaticValue(stringSet(nil)), Description: description + " Defaults to an empty set and replaces the complete list."}
	}
	resp.Schema = schema.Schema{Description: "Authoritatively manages the configured license policy. Unlisted licenses are denied by Socket. Reads the license-policy view and writes with merge_update=false. Destroy leaves the live policy in place.", Attributes: attrs}
}
func (r *licensePolicyResource) apply(ctx context.Context, m *licensePolicyModel) error {
	p := socket.LicensePolicy{}
	for _, pair := range []struct {
		s   types.Set
		out *[]string
	}{{m.Allow, &p.Allow}, {m.Warn, &p.Warn}, {m.Monitor, &p.Monitor}, {m.Options, &p.Options}} {
		if d := pair.s.ElementsAs(ctx, pair.out, false); d.HasError() {
			return fmt.Errorf("decode planned policy: %v", d)
		}
	}
	return r.data.policies.ReplaceLicense(ctx, m.Organization.ValueString(), p)
}
func (r *licensePolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m licensePolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Unable to replace license policy", err.Error())
		return
	}
	m.ID = m.Organization
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *licensePolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m licensePolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.policies.ReadLicense(ctx, m.Organization.ValueString())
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
func (r *licensePolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m licensePolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Unable to replace license policy", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (*licensePolicyResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}
func (*licensePolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importPolicy(ctx, req, resp)
}

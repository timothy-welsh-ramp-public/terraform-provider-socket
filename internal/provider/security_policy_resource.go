package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/socket"
)

type securityPolicyResource struct{ resourceBase }
type securityPolicyModel struct {
	ID           types.String `tfsdk:"id"`
	Organization types.String `tfsdk:"organization"`
	Default      types.String `tfsdk:"default"`
	Rules        types.Map    `tfsdk:"rules"`
}

func (*securityPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_security_policy"
}
func (*securityPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Authoritatively manages all custom security policy rules for one organization. Writes reset overrides before applying the desired rules; these requests are not atomic. Destroy leaves the live policy in place.", Attributes: map[string]schema.Attribute{
		"id": idAttribute(), "organization": organizationAttribute(),
		"default": schema.StringAttribute{Optional: true, Computed: true, Default: stringdefault.StaticString("medium"), Description: "Baseline policy: low, medium, or high. Defaults to medium. Use an explicit baseline; the API value default does not round-trip.", Validators: []validator.String{stringvalidator.OneOf("low", "medium", "high")}},
		"rules":   schema.MapAttribute{Required: true, ElementType: types.StringType, Description: "Complete map of custom alert type to action: defer, error, warn, monitor, or ignore. An empty map resets all overrides. Omitting a previously managed rule removes its override.", Validators: []validator.Map{mapvalidator.KeysAre(stringvalidator.OneOf(socket.SecurityRuleNames()...)), mapvalidator.ValueStringsAre(stringvalidator.OneOf("defer", "error", "warn", "monitor", "ignore"))}},
	}}
}
func (r *securityPolicyResource) apply(ctx context.Context, m *securityPolicyModel) error {
	rules := map[string]string{}
	d := m.Rules.ElementsAs(ctx, &rules, false)
	if d.HasError() {
		return fmt.Errorf("decode planned policy: %v", d)
	}
	policy := socket.SecurityPolicy{Default: m.Default.ValueString(), Rules: map[string]socket.SecurityRule{}}
	for k, v := range rules {
		policy.Rules[k] = socket.SecurityRule{Action: v}
	}
	return r.data.policies.ReplaceSecurity(ctx, m.Organization.ValueString(), policy)
}
func (r *securityPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m securityPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Unable to replace security policy", err.Error())
		return
	}
	m.ID = m.Organization
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (r *securityPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m securityPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.data.policies.ReadSecurity(ctx, m.Organization.ValueString())
	// A policy 404 may mean an API-generation migration or missing organization.
	// Do not silently forget organization-wide policy state on this error.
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
func (r *securityPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m securityPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.apply(ctx, &m); err != nil {
		resp.Diagnostics.AddError("Unable to replace security policy", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
func (*securityPolicyResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}
func (*securityPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importPolicy(ctx, req, resp)
}

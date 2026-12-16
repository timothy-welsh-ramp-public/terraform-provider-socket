package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func identifierValidators() []validator.String {
	return []validator.String{stringvalidator.RegexMatches(identifierPattern, "Use only ASCII letters, digits, dots, underscores, and hyphens."), stringvalidator.NoneOf(".", "..")}
}
func organizationAttribute() schema.StringAttribute {
	return schema.StringAttribute{Required: true, Description: "Socket organization slug. Changing this creates a new resource.", Validators: identifierValidators(), PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}}
}
func idAttribute() schema.StringAttribute {
	return schema.StringAttribute{Computed: true, Description: "Resource identifier.", PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}}
}

type resourceBase struct{ data *services }

func (r *resourceBase) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(*services)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected Socket services, got %T", req.ProviderData))
		return
	}
	r.data = data
}
func importPair(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, attribute string) {
	org, id, ok := strings.Cut(req.ID, "/")
	if !ok || !identifierPattern.MatchString(org) || !identifierPattern.MatchString(id) || org == "." || org == ".." || id == "." || id == ".." {
		resp.Diagnostics.AddError("Invalid import identifier", "Use organization/"+attribute+".")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), org)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attribute), id)...)
}
func importPolicy(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !identifierPattern.MatchString(req.ID) || req.ID == "." || req.ID == ".." {
		resp.Diagnostics.AddError("Invalid import identifier", "Use the Socket organization slug.")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}
func stringSet(values []string) types.Set {
	items := make([]attr.Value, 0, len(values))
	for _, v := range values {
		items = append(items, types.StringValue(v))
	}
	return types.SetValueMust(types.StringType, items)
}

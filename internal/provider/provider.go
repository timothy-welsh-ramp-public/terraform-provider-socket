package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/timothy-welsh-ramp-public/terraform-provider-socket/internal/socket"
)

type socketProvider struct{ version string }
type providerModel struct {
	APIToken types.String `tfsdk:"api_token"`
	BaseURL  types.String `tfsdk:"base_url"`
}
type services struct {
	client   *socket.Client
	policies socket.PolicyService
}

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &socketProvider{version: version} }
}
func (p *socketProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "socket"
	resp.Version = p.version
}
func (p *socketProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manage Socket organization policies, repositories, and repository labels.", Attributes: map[string]schema.Attribute{
		"api_token": schema.StringAttribute{Optional: true, Sensitive: true, Description: "Socket organization API token. Defaults to SOCKET_API_TOKEN. Prefer the environment variable to keep credentials out of configuration."},
		"base_url":  schema.StringAttribute{Optional: true, Description: "Socket API base URL. Defaults to https://api.socket.dev/v0. Override for testing or a compatible API proxy."},
	}}
}
func (p *socketProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.APIToken.IsUnknown() || config.BaseURL.IsUnknown() {
		resp.Diagnostics.AddError("Unknown provider configuration", "api_token and base_url must be known before planning.")
		return
	}
	token := os.Getenv("SOCKET_API_TOKEN")
	if !config.APIToken.IsNull() {
		token = config.APIToken.ValueString()
	}
	baseURL := socket.DefaultBaseURL
	if !config.BaseURL.IsNull() {
		baseURL = config.BaseURL.ValueString()
	}
	client, err := socket.NewClient(baseURL, token, p.version)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Socket configuration", err.Error())
		return
	}
	data := &services{client: client, policies: socket.NewLegacyPolicies(client)}
	resp.ResourceData = data
	resp.DataSourceData = data
}
func (p *socketProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource { return &securityPolicyResource{} }, func() resource.Resource { return &licensePolicyResource{} }, func() resource.Resource { return &repositoryResource{} }, func() resource.Resource { return &labelResource{} }, func() resource.Resource { return &alertTriageResource{} }}
}
func (p *socketProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &securityPolicyDataSource{} },
		func() datasource.DataSource { return &licensePolicyDataSource{} },
		func() datasource.DataSource { return &repositoryDataSource{} },
		func() datasource.DataSource { return &labelDataSource{} },
		func() datasource.DataSource { return &alertTriageDataSource{} },
	}
}

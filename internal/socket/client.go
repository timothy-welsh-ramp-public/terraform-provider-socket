// Package socket implements the Socket REST API used by the provider.
package socket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const DefaultBaseURL = "https://api.socket.dev/v0"

// Client is shared by resources configured through one provider instance.
// Requests are not retried: a policy reset or mutation may already have succeeded.
type Client struct {
	baseURL   string
	token     string
	userAgent string
	http      *http.Client
	policyMu  sync.Mutex
	triageMu  sync.Mutex
}

type APIError struct {
	Method, Path string
	StatusCode   int
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Socket API %s %s returned HTTP %d", e.Method, e.Path, e.StatusCode)
}
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func NewClient(baseURL, token, version string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("base_url must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}
	if strings.TrimSpace(token) == "" {
		return nil, fmt.Errorf("an API token is required")
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), token: token, userAgent: "terraform-provider-socket/" + version,
		http: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (c *Client) do(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("create Socket request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Socket request failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		// Do not include server response bodies: upstream errors can echo credentials.
		return &APIError{Method: method, Path: req.URL.EscapedPath(), StatusCode: res.StatusCode}
	}
	if output == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(output); err != nil {
		return fmt.Errorf("decode Socket response: %w", err)
	}
	return nil
}

func orgPath(org string) string { return "/orgs/" + url.PathEscape(org) }

// PolicyService is the only policy interface used by Terraform resources.
// Implement a replacement adapter here when an organization migrates API generations.
// Each method owns the entire configured policy; it must not merge omitted rules.
type PolicyService interface {
	ReadSecurity(context.Context, string) (SecurityPolicy, error)
	ReplaceSecurity(context.Context, string, SecurityPolicy) error
	ReadLicense(context.Context, string) (LicensePolicy, error)
	ReplaceLicense(context.Context, string, LicensePolicy) error
}

type LegacyPolicies struct{ client *Client }

func NewLegacyPolicies(c *Client) PolicyService { return &LegacyPolicies{client: c} }

type SecurityRule struct {
	Action string `json:"action"`
}
type SecurityPolicy struct {
	Default string                  `json:"securityPolicyDefault"`
	Rules   map[string]SecurityRule `json:"securityPolicyRules"`
}

func (p *LegacyPolicies) ReadSecurity(ctx context.Context, org string) (SecurityPolicy, error) {
	var policy SecurityPolicy
	err := p.client.do(ctx, "GET", orgPath(org)+"/settings/security-policy?custom_rules_only=true", nil, &policy)
	if err != nil {
		return policy, err
	}
	if policy.Rules == nil || !slices.Contains([]string{"low", "medium", "high"}, policy.Default) {
		return policy, fmt.Errorf("unrecognized v0 security policy response; check the organization's policy API generation")
	}
	for name, rule := range policy.Rules {
		if !slices.Contains([]string{"defer", "error", "warn", "monitor", "ignore"}, rule.Action) {
			return policy, fmt.Errorf("unrecognized action in security rule %q; check the organization's policy API generation", name)
		}
	}
	return policy, nil
}
func (p *LegacyPolicies) ReplaceSecurity(ctx context.Context, org string, policy SecurityPolicy) error {
	p.client.policyMu.Lock()
	defer p.client.policyMu.Unlock()
	// Validate before the destructive reset; typos must not erase existing rules.
	if !slices.Contains([]string{"low", "medium", "high"}, policy.Default) {
		return fmt.Errorf("invalid security policy default %q; use low, medium, or high (the API value default does not round-trip)", policy.Default)
	}
	for name, rule := range policy.Rules {
		if !slices.Contains(SecurityRuleNames(), name) {
			return fmt.Errorf("unsupported security rule %q; update the v0 alert catalog before applying", name)
		}
		if !slices.Contains([]string{"defer", "error", "warn", "monitor", "ignore"}, rule.Action) {
			return fmt.Errorf("invalid action for security rule %q", name)
		}
	}
	path := orgPath(org) + "/settings/security-policy?custom_rules_only=true"
	if policy.Rules == nil {
		policy.Rules = map[string]SecurityRule{}
	}
	// The API forbids combining resetPolicyRules with policyRules in one request.
	if err := p.client.do(ctx, "POST", path, map[string]any{"resetPolicyRules": true}, nil); err != nil {
		return fmt.Errorf("reset security policy overrides: %w", err)
	}
	if err := p.client.do(ctx, "POST", path, map[string]any{"policyDefault": policy.Default, "policyRules": policy.Rules}, nil); err != nil {
		return fmt.Errorf("security policy reset succeeded but applying the desired policy failed; rules may be reset. Run terraform plan and apply again to recover: %w", err)
	}
	return nil
}

type LicensePolicy struct {
	Allow   []string `json:"allow"`
	Warn    []string `json:"warn"`
	Monitor []string `json:"monitor"`
	Options []string `json:"options"`
}

func (p *LegacyPolicies) ReadLicense(ctx context.Context, org string) (LicensePolicy, error) {
	var policy LicensePolicy
	// The deprecated GET returns an expanded license catalog, not these lists.
	// The view also includes computed deny entries, which are intentionally ignored.
	err := p.client.do(ctx, "GET", orgPath(org)+"/settings/license-policy/view", nil, &policy)
	if err != nil {
		return policy, err
	}
	if policy.Allow == nil || policy.Warn == nil || policy.Monitor == nil || policy.Options == nil {
		return policy, fmt.Errorf("unrecognized v0 license policy view; expected allow, warn, monitor, and options arrays")
	}
	return policy, nil
}
func (p *LegacyPolicies) ReplaceLicense(ctx context.Context, org string, policy LicensePolicy) error {
	p.client.policyMu.Lock()
	defer p.client.policyMu.Unlock()
	if policy.Allow == nil {
		policy.Allow = []string{}
	}
	if policy.Warn == nil {
		policy.Warn = []string{}
	}
	if policy.Monitor == nil {
		policy.Monitor = []string{}
	}
	if policy.Options == nil {
		policy.Options = []string{}
	}
	return p.client.do(ctx, "POST", orgPath(org)+"/settings/license-policy?merge_update=false", policy, nil)
}

type Repository struct {
	ID            string  `json:"id,omitempty"`
	Slug          string  `json:"slug,omitempty"`
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	Homepage      *string `json:"homepage"`
	Visibility    string  `json:"visibility"`
	Archived      bool    `json:"archived"`
	DefaultBranch *string `json:"default_branch"`
	Workspace     string  `json:"workspace"`
}

func (c *Client) ReadRepository(ctx context.Context, org, slug string) (Repository, error) {
	var repo Repository
	err := c.do(ctx, "GET", orgPath(org)+"/repos/"+url.PathEscape(slug), nil, &repo)
	return repo, err
}
func (c *Client) SaveRepository(ctx context.Context, org, slug string, repo Repository) (Repository, error) {
	path := orgPath(org) + "/repos"
	var payload any = repo
	if slug != "" {
		path += "/" + url.PathEscape(slug)
		// Neither the ID nor slug are writable through the update API.
		payload = struct {
			Name          string  `json:"name"`
			Description   *string `json:"description"`
			Homepage      *string `json:"homepage"`
			Visibility    string  `json:"visibility"`
			Archived      bool    `json:"archived"`
			DefaultBranch *string `json:"default_branch"`
			Workspace     string  `json:"workspace"`
		}{repo.Name, repo.Description, repo.Homepage, repo.Visibility, repo.Archived, repo.DefaultBranch, repo.Workspace}
	}
	var result Repository
	err := c.do(ctx, "POST", path, payload, &result)
	return result, err
}
func (c *Client) DeleteRepository(ctx context.Context, org, slug string) error {
	return c.do(ctx, "DELETE", orgPath(org)+"/repos/"+url.PathEscape(slug), nil, nil)
}

type Label struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	RepositoryIDs []string `json:"repository_ids"`
}

func (c *Client) ReadLabel(ctx context.Context, org, id string) (Label, error) {
	var label Label
	err := c.do(ctx, "GET", orgPath(org)+"/repos/labels/"+url.PathEscape(id), nil, &label)
	return label, err
}
func (c *Client) SaveLabel(ctx context.Context, org, id, name string) (Label, error) {
	path := orgPath(org) + "/repos/labels"
	method := "POST"
	if id != "" {
		path += "/" + url.PathEscape(id)
		method = "PUT"
	}
	var label Label
	err := c.do(ctx, method, path, map[string]string{"name": name}, &label)
	return label, err
}
func (c *Client) DeleteLabel(ctx context.Context, org, id string) error {
	return c.do(ctx, "DELETE", orgPath(org)+"/repos/labels/"+url.PathEscape(id), nil, nil)
}
func (c *Client) ReplaceLabelRepositories(ctx context.Context, org, id string, before, after []string) error {
	old, want := map[string]bool{}, map[string]bool{}
	for _, v := range before {
		old[v] = true
	}
	for _, v := range after {
		want[v] = true
	}
	// Add first to minimize the interval during which a repository loses scope.
	for _, v := range after {
		if !old[v] {
			if err := c.do(ctx, "POST", orgPath(org)+"/repos/labels/"+url.PathEscape(id)+"/associate", map[string]string{"repository_id": v}, nil); err != nil {
				return err
			}
		}
	}
	for _, v := range before {
		if !want[v] {
			if err := c.do(ctx, "POST", orgPath(org)+"/repos/labels/"+url.PathEscape(id)+"/disassociate", map[string]string{"repository_id": v}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

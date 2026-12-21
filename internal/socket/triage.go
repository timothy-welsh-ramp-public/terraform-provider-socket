package socket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strconv"
)

// AlertTriage is one dashboard alert-triage entry. Nil selectors are wildcards;
// an explicitly empty namespace is preserved because it can mean unscoped packages.
// The read API uses snake_case; writes use a separate camelCase payload below.
type AlertTriage struct {
	ID               string  `json:"uuid"`
	PackageType      *string `json:"package_type"`
	PackageNamespace *string `json:"package_namespace"`
	PackageName      *string `json:"package_name"`
	PackageVersion   *string `json:"package_version"`
	AlertKey         *string `json:"alert_key"`
	AlertType        *string `json:"alert_type"`
	FixAvailable     *string `json:"fix_available"`
	PatchAvailable   *string `json:"patch_available"`
	KEVs             *string `json:"kevs"`
	CVEOrGHSAID      *string `json:"cve_or_ghsa_id"`
	Reachability     *string `json:"reachability"`
	CVSSScoreCmp     *string `json:"cvss_score_cmp"`
	Note             string  `json:"note"`
	State            string  `json:"state"`
}

func (c *Client) ListAlertTriages(ctx context.Context, org string) ([]AlertTriage, error) {
	result := []AlertTriage{}
	pages, ids := map[int]bool{}, map[string]bool{}
	for page := 1; page != 0; {
		if page < 1 || pages[page] {
			return nil, fmt.Errorf("invalid alert-triage pagination")
		}
		pages[page] = true
		var response struct {
			Results  *[]AlertTriage  `json:"results"`
			NextPage json.RawMessage `json:"nextPage"`
		}
		path := orgPath(org) + "/triage/alerts?per_page=100&sort=created_at&direction=asc&page=" + strconv.Itoa(page)
		if err := c.do(ctx, "GET", path, nil, &response); err != nil {
			return nil, err
		}
		if response.Results == nil || response.NextPage == nil {
			return nil, fmt.Errorf("unrecognized alert-triage listing response")
		}
		for _, entry := range *response.Results {
			if entry.ID == "" || ids[entry.ID] {
				return nil, fmt.Errorf("missing or duplicate alert-triage UUID in listing")
			}
			if !slices.Contains([]string{"block", "ignore", "inherit", "monitor", "warn"}, entry.State) {
				return nil, fmt.Errorf("unrecognized alert-triage state")
			}
			ids[entry.ID] = true
			result = append(result, entry)
		}
		page = 0
		if err := json.Unmarshal(response.NextPage, &page); err != nil {
			return nil, fmt.Errorf("invalid alert-triage nextPage: %w", err)
		}
	}
	return result, nil
}

func (c *Client) ReadAlertTriage(ctx context.Context, org, id string) (AlertTriage, error) {
	entries, err := c.ListAlertTriages(ctx, org)
	if err != nil {
		return AlertTriage{}, err
	}
	for _, entry := range entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return AlertTriage{}, &APIError{Method: "GET", Path: orgPath(org) + "/triage/alerts/" + url.PathEscape(id), StatusCode: 404}
}

func (c *Client) SaveAlertTriage(ctx context.Context, org string, entry AlertTriage, force bool) error {
	// Send every mutable selector on updates, including nulls, so removing a
	// configured filter clears it instead of retaining a previous server value.
	payload := struct {
		ID               string  `json:"uuid,omitempty"`
		PackageType      *string `json:"packageType"`
		PackageNamespace *string `json:"packageNamespace"`
		PackageName      *string `json:"packageName"`
		PackageVersion   *string `json:"packageVersion"`
		AlertKey         *string `json:"alertKey"`
		AlertType        *string `json:"alertType"`
		FixAvailable     string  `json:"fixAvailable"`
		PatchAvailable   string  `json:"patchAvailable"`
		KEVs             string  `json:"kevs"`
		CVEOrGHSAID      *string `json:"cveOrGhsaId"`
		Reachability     string  `json:"reachability"`
		CVSSScoreCmp     *string `json:"cvssScoreCmp"`
		Note             string  `json:"note"`
		State            string  `json:"state"`
	}{entry.ID, entry.PackageType, entry.PackageNamespace, entry.PackageName, entry.PackageVersion,
		entry.AlertKey, entry.AlertType, wildcard(entry.FixAvailable), wildcard(entry.PatchAvailable), wildcard(entry.KEVs),
		entry.CVEOrGHSAID, wildcard(entry.Reachability), entry.CVSSScoreCmp, entry.Note, entry.State}
	return c.do(ctx, "POST", orgPath(org)+"/triage/alerts?force="+strconv.FormatBool(force), map[string]any{"alertTriage": []any{payload}}, nil)
}

// CreateAlertTriage identifies the new UUID by comparing paginated snapshots.
// The documented POST response does not return the created UUID. Never select an
// existing entry or guess between concurrent identical creations, and never retry
// a POST: it might already have created an entry.
func (c *Client) CreateAlertTriage(ctx context.Context, org string, entry AlertTriage, force bool) (AlertTriage, error) {
	c.triageMu.Lock()
	defer c.triageMu.Unlock()
	before, err := c.ListAlertTriages(ctx, org)
	if err != nil {
		return AlertTriage{}, err
	}
	known := map[string]bool{}
	for _, v := range before {
		known[v.ID] = true
	}
	entry.ID = ""
	if err := c.SaveAlertTriage(ctx, org, entry, force); err != nil {
		return AlertTriage{}, fmt.Errorf("create alert triage: %w; the request may have succeeded. Inspect the dashboard and import any created entry before retrying", err)
	}
	after, err := c.ListAlertTriages(ctx, org)
	if err != nil {
		return AlertTriage{}, fmt.Errorf("triage POST succeeded but UUID discovery failed: %w; import the created entry before retrying", err)
	}
	matches := []AlertTriage{}
	for _, candidate := range after {
		if !known[candidate.ID] && equalTriage(candidate, entry) {
			matches = append(matches, candidate)
		}
	}
	if len(matches) != 1 {
		return AlertTriage{}, fmt.Errorf("triage POST succeeded but a unique new UUID could not be identified; inspect the dashboard and import the created entry before retrying")
	}
	return matches[0], nil
}

func (c *Client) DeleteAlertTriage(ctx context.Context, org, id string) error {
	return c.do(ctx, "DELETE", orgPath(org)+"/triage/alerts/"+url.PathEscape(id), nil, nil)
}
func wildcard(v *string) string {
	if v == nil {
		return "*"
	}
	return *v
}
func equalTriage(a, b AlertTriage) bool {
	a.ID, b.ID = "", ""
	// The API can represent these wildcard enums as null or "*".
	for _, v := range []*AlertTriage{&a, &b} {
		for _, field := range []**string{&v.FixAvailable, &v.PatchAvailable, &v.KEVs, &v.Reachability} {
			value := wildcard(*field)
			*field = &value
		}
	}
	return reflect.DeepEqual(a, b)
}

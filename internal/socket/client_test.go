package socket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := NewClient(server.URL+"/v0", "test-token", "test")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestSecurityReplacementRemovesOmittedRules(t *testing.T) {
	rules := map[string]SecurityRule{"criticalCVE": {Action: "warn"}, "installScripts": {Action: "error"}}
	requests := 0
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing bearer authentication")
		}
		if r.URL.Path != "/v0/orgs/ramp/settings/security-policy" || r.URL.Query().Get("custom_rules_only") != "true" {
			t.Errorf("unexpected URL %s", r.URL)
		}
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(SecurityPolicy{Default: "high", Rules: rules})
			return
		}
		var payload map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		requests++
		if _, ok := payload["resetPolicyRules"]; ok {
			if len(payload) != 1 {
				t.Error("reset and update must be separate requests")
			}
			rules = map[string]SecurityRule{}
		} else {
			var updates map[string]SecurityRule
			if err := json.Unmarshal(payload["policyRules"], &updates); err != nil {
				t.Error(err)
			}
			// Match the real API's merge behavior: omission alone cannot remove a rule.
			for k, v := range updates {
				rules[k] = v
			}
		}
		fmt.Fprint(w, `{}`)
	})
	policies := NewLegacyPolicies(client)
	desired := SecurityPolicy{Default: "high", Rules: map[string]SecurityRule{"criticalCVE": {Action: "error"}}}
	if err := policies.ReplaceSecurity(context.Background(), "ramp", desired); err != nil {
		t.Fatal(err)
	}
	got, err := policies.ReadSecurity(context.Background(), "ramp")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || !reflect.DeepEqual(got, desired) {
		t.Fatalf("replacement did not converge: requests=%d got=%+v", requests, got)
	}
	if err := policies.ReplaceSecurity(context.Background(), "ramp", SecurityPolicy{Default: "medium"}); err != nil {
		t.Fatal(err)
	}
	if len(rules) != 0 {
		t.Fatal("empty desired map did not reset overrides")
	}
}

func TestSecurityValidationPrecedesReset(t *testing.T) {
	requests := 0
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) { requests++; fmt.Fprint(w, `{}`) })
	for _, policy := range []SecurityPolicy{
		{Default: "invalid"},
		{Default: "default"},
		{Default: "medium", Rules: map[string]SecurityRule{"typo": {Action: "error"}}},
		{Default: "medium", Rules: map[string]SecurityRule{"criticalCVE": {Action: "invalid"}}},
	} {
		if err := NewLegacyPolicies(client).ReplaceSecurity(context.Background(), "ramp", policy); err == nil {
			t.Fatal("invalid policy accepted")
		}
	}
	if requests != 0 {
		t.Fatal("validation sent destructive request")
	}
}

func TestSecurityPartialFailureAndNoRetry(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			requests := 0
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests == failAt {
					http.Error(w, "test-token", http.StatusServiceUnavailable)
					return
				}
				fmt.Fprint(w, `{}`)
			})
			err := NewLegacyPolicies(client).ReplaceSecurity(context.Background(), "ramp", SecurityPolicy{Default: "medium"})
			if err == nil || requests != failAt {
				t.Fatalf("err=%v requests=%d", err, requests)
			}
			if strings.Contains(err.Error(), "test-token") {
				t.Fatal("error leaked credentials")
			}
			if failAt == 2 && !strings.Contains(err.Error(), "reset succeeded") {
				t.Fatal("partial failure lacks recovery guidance")
			}
		})
	}
}

func TestLicenseReplacementDisablesMergeAndReadsView(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			if r.URL.Path != "/v0/orgs/ramp/settings/license-policy/view" {
				t.Errorf("expected policy view, got %s", r.URL.Path)
			}
			fmt.Fprint(w, `{"allow":["permissive","pkg:npm/example@1.0.0"],"warn":[],"monitor":[],"options":[],"deny":["computed"]}`)
			return
		}
		if r.URL.Path != "/v0/orgs/ramp/settings/license-policy" || r.URL.Query().Get("merge_update") != "false" {
			t.Errorf("expected explicit replacement write, got %s", r.URL)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if len(body) != 4 {
			t.Errorf("missing license lists: %v", body)
		}
		for _, k := range []string{"allow", "warn", "monitor", "options"} {
			if values, ok := body[k].([]any); !ok || len(values) != 0 {
				t.Errorf("%s must be an empty array, got %v", k, body[k])
			}
		}
		fmt.Fprint(w, `{}`)
	})
	policies := NewLegacyPolicies(client)
	if err := policies.ReplaceLicense(context.Background(), "ramp", LicensePolicy{}); err != nil {
		t.Fatal(err)
	}
	got, err := policies.ReadLicense(context.Background(), "ramp")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Allow, []string{"permissive", "pkg:npm/example@1.0.0"}) {
		t.Fatal("license class was not preserved")
	}
}

func TestLabelMembershipReconciliation(t *testing.T) {
	var operations []string
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		json.NewDecoder(r.Body).Decode(&payload)
		operations = append(operations, r.URL.Path+":"+payload["repository_id"])
		fmt.Fprint(w, `{}`)
	})
	if err := client.ReplaceLabelRepositories(context.Background(), "ramp", "label-1", []string{"keep", "remove"}, []string{"keep", "add"}); err != nil {
		t.Fatal(err)
	}
	expected := []string{"/v0/orgs/ramp/repos/labels/label-1/associate:add", "/v0/orgs/ramp/repos/labels/label-1/disassociate:remove"}
	if !reflect.DeepEqual(operations, expected) {
		t.Fatalf("operations=%v", operations)
	}
}

func TestRepositoryUpdateOmitsImmutableFields(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v0/orgs/ramp/repos/repo-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]any
		json.NewDecoder(r.Body).Decode(&payload)
		for _, key := range []string{"slug", "id"} {
			if _, ok := payload[key]; ok {
				t.Errorf("immutable %s sent", key)
			}
		}
		fmt.Fprint(w, `{"id":"repo-id","slug":"renamed","name":"Renamed"}`)
	})
	got, err := client.SaveRepository(context.Background(), "ramp", "repo-1", Repository{ID: "repo-id", Slug: "repo-1", Name: "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Slug != "renamed" || got.ID != "repo-id" {
		t.Fatalf("rename must preserve ID and return the new slug: %+v", got)
	}
}

func TestClientRedirectNotFollowed(t *testing.T) {
	called := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer destination.Close()
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, destination.URL, http.StatusFound) })
	_, err := client.ReadRepository(context.Background(), "ramp", "repo")
	if err == nil || called {
		t.Fatal("redirect followed or accepted")
	}
}

func TestClientErrorsAndCancellation(t *testing.T) {
	for _, status := range []int{401, 403, 404, 409, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "test-token", status) })
			_, err := client.ReadRepository(context.Background(), "ramp", "repo")
			if err == nil || IsNotFound(err) != (status == 404) || strings.Contains(err.Error(), "test-token") {
				t.Fatalf("unexpected error %v", err)
			}
		})
	}
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := client.ReadRepository(ctx, "ramp", "repo"); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}

func TestNewClientRejectsInvalidConfiguration(t *testing.T) {
	for _, base := range []string{"", "api.socket.dev", "file:///tmp/test", "https://token@api.socket.dev/v0", "https://api.socket.dev/v0?query=1", "https://api.socket.dev/#fragment"} {
		if _, err := NewClient(base, "token", "test"); err == nil {
			t.Errorf("accepted %q", base)
		}
	}
	if _, err := NewClient(DefaultBaseURL, "  ", "test"); err == nil {
		t.Fatal("accepted empty token")
	}
}

func TestUnrecognizedPolicyResponsesFailClosed(t *testing.T) {
	for _, body := range []string{`{}`, `null`, `{"allow":["MIT"]}`, `{"license_policy_org_id":"default","license_policy":{"MIT":{"allowed":true}}}`, `{"rules":[]}`, `{"securityPolicyDefault":"medium","securityPolicyRules":{"criticalCVE":{"action":"unknown"}}}`, `{"securityPolicyDefault":"default","securityPolicyRules":{}}`} {
		t.Run(body, func(t *testing.T) {
			client := testClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
			policies := NewLegacyPolicies(client)
			if _, err := policies.ReadSecurity(context.Background(), "ramp"); err == nil {
				t.Fatal("unexpected security shape accepted")
			}
			if _, err := policies.ReadLicense(context.Background(), "ramp"); err == nil {
				t.Fatal("unexpected license shape accepted")
			}
		})
	}
}

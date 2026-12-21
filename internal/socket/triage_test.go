package socket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func triageText(s string) *string { return &s }

func TestTriageReadPaginationAndMissing(t *testing.T) {
	pages := []string{}
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v0/orgs/example/triage/alerts" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if r.URL.Query().Get("per_page") != "100" {
			t.Error("missing page size")
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		if page == "1" {
			fmt.Fprint(w, `{"results":[{"uuid":"first","state":"warn"}],"nextPage":2}`)
		} else {
			fmt.Fprint(w, `{"results":[{"uuid":"target","state":"ignore","package_namespace":"","package_name":"fixture","fix_available":null}],"nextPage":null}`)
		}
	})
	entry, err := c.ReadAlertTriage(context.Background(), "example", "target")
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "target" || entry.PackageNamespace == nil || *entry.PackageNamespace != "" || entry.FixAvailable != nil {
		t.Fatalf("lost nullable selector: %+v", entry)
	}
	if !reflect.DeepEqual(pages, []string{"1", "2"}) {
		t.Fatal(pages)
	}
	_, err = c.ReadAlertTriage(context.Background(), "example", "missing")
	if !IsNotFound(err) {
		t.Fatalf("expected missing entry, got %v", err)
	}
}
func TestTriageListRejectsIncompleteAndLoopingResponses(t *testing.T) {
	for _, response := range []string{
		`{"results":[]}`, `{"nextPage":null}`, `{"results":[],"nextPage":1}`,
		`{"results":[{"uuid":"x","state":"unknown"}],"nextPage":null}`,
		`{"results":[{"state":"warn"}],"nextPage":null}`,
		`{"results":[{"uuid":"x","state":"warn"},{"uuid":"x","state":"warn"}],"nextPage":null}`,
	} {
		t.Run(response, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, response) })
			if _, err := c.ListAlertTriages(context.Background(), "example"); err == nil {
				t.Fatal("accepted invalid listing")
			}
		})
	}
}
func TestTriageUpdateClearsFiltersAndTargetsUUID(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v0/orgs/example/triage/alerts" || r.URL.Query().Get("force") != "true" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		var body map[string][]map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		rules := body["alertTriage"]
		if len(rules) != 1 {
			t.Fatalf("unexpected batch: %v", body)
		}
		p := rules[0]
		if p["uuid"] != "one-uuid" || p["state"] != "ignore" || p["note"] != "reason" || p["packageNamespace"] != "" {
			t.Errorf("unexpected payload: %v", p)
		}
		for _, field := range []string{"packageType", "packageName", "packageVersion", "alertKey", "alertType", "cveOrGhsaId", "cvssScoreCmp"} {
			if value, ok := p[field]; !ok || value != nil {
				t.Errorf("selector %s was not explicitly cleared", field)
			}
		}
		for _, field := range []string{"fixAvailable", "patchAvailable", "reachability", "kevs"} {
			if p[field] != "*" {
				t.Errorf("missing wildcard %s", field)
			}
		}
		if _, ok := p["package_name"]; ok {
			t.Error("read fields leaked into write payload")
		}
		fmt.Fprint(w, `{"result":"success"}`)
	})
	err := c.SaveAlertTriage(context.Background(), "example", AlertTriage{ID: "one-uuid", State: "ignore", Note: "reason", PackageNamespace: triageText("")}, true)
	if err != nil {
		t.Fatal(err)
	}
}
func TestTriageCreateDiscoversOnlyNewUUID(t *testing.T) {
	for _, ambiguous := range []bool{false, true} {
		t.Run(fmt.Sprint(ambiguous), func(t *testing.T) {
			posted := false
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					if posted {
						t.Error("creation retried")
					}
					posted = true
					var payload map[string][]map[string]any
					json.NewDecoder(r.Body).Decode(&payload)
					if _, ok := payload["alertTriage"][0]["uuid"]; ok {
						t.Error("create sent UUID")
					}
					fmt.Fprint(w, `{"result":"success"}`)
					return
				}
				entries := []AlertTriage{{ID: "preexisting", State: "warn"}}
				if posted {
					entries = append(entries, AlertTriage{ID: "new", State: "warn"})
					if ambiguous {
						entries = append(entries, AlertTriage{ID: "concurrent", State: "warn"})
					}
				}
				json.NewEncoder(w).Encode(map[string]any{"results": entries, "nextPage": nil})
			})
			got, err := c.CreateAlertTriage(context.Background(), "example", AlertTriage{State: "warn"}, false)
			if ambiguous {
				if err == nil || !strings.Contains(err.Error(), "import") {
					t.Fatalf("expected recovery diagnostic, got %v", err)
				}
			} else if err != nil || got.ID != "new" {
				t.Fatalf("got %+v %v", got, err)
			}
		})
	}
}
func TestTriageFailedCreateIsNotRetried(t *testing.T) {
	posts := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, `{"results":[],"nextPage":null}`)
			return
		}
		posts++
		w.WriteHeader(503)
	})
	_, err := c.CreateAlertTriage(context.Background(), "example", AlertTriage{State: "warn"}, false)
	if err == nil || !strings.Contains(err.Error(), "may have succeeded") || posts != 1 {
		t.Fatalf("%v, posts=%d", err, posts)
	}
}
func TestTriageListPermissionFailureIsNotMissing(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) })
	_, err := c.ReadAlertTriage(context.Background(), "example", "uuid")
	if err == nil || IsNotFound(err) {
		t.Fatalf("permission failure lost: %v", err)
	}
}
func TestTriageDeleteTargetsOnlyUUID(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "DELETE" || r.URL.Path != "/v0/orgs/example/triage/alerts/one-uuid" {
			t.Errorf("unexpected delete: %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, `{"result":"success"}`)
	})
	if err := c.DeleteAlertTriage(context.Background(), "example", "one-uuid"); err != nil {
		t.Fatal(err)
	}
}

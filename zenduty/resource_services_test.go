package zenduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testServiceTeamA = "1cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f"
	testServiceTeamB = "2cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f"
	testServiceESP   = "3cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f"
	testServiceID    = "4cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f"
)

func testServiceConfig(team string, extra map[string]interface{}) map[string]interface{} {
	config := map[string]interface{}{"name": "payments", "team_id": team, "escalation_policy": testServiceESP}
	for k, v := range extra {
		config[k] = v
	}
	return config
}

// A new team_id moves the service in place: it must never plan a replacement
// (which would delete the service and its integration keys), and the move has
// to reach the API before the update that is addressed to the new team.
func TestServiceTeamChangeMovesService(t *testing.T) {
	r := resourceServices()
	existing := &terraform.InstanceState{
		ID:         testServiceID,
		Attributes: map[string]string{"id": testServiceID, "name": "payments", "team_id": testServiceTeamA, "escalation_policy": testServiceESP},
	}
	diff, err := r.Diff(context.Background(), existing, terraform.NewResourceConfigRaw(testServiceConfig(testServiceTeamB, nil)), nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if diff == nil || diff.RequiresNew() {
		t.Fatalf("diff = %v, want an in-place update", diff)
	}

	var calls []string
	var move map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/move/") {
			if err := json.NewDecoder(r.Body).Decode(&move); err != nil {
				t.Errorf("decode move body: %v", err)
			}
		}
		w.Write([]byte(`{"unique_id": "` + testServiceID + `", "name": "payments", "escalation_policy": "` + testServiceESP + `"}`))
	}))
	defer server.Close()

	sla := "5cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f"
	d := plannedData(t, r, testServiceConfig(testServiceTeamA, nil), testServiceConfig(testServiceTeamB, map[string]interface{}{"sla": sla}))
	d.SetId(testServiceID)
	if diags := resourceUpdateServices(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}

	servicePath := "/api/account/teams/" + testServiceTeamB + "/services/" + testServiceID + "/"
	wantCalls := []string{
		"POST /api/account/teams/" + testServiceTeamA + "/services/" + testServiceID + "/move/",
		"PATCH " + servicePath,
		"GET " + servicePath,
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Errorf("calls = %v\nwant %v", calls, wantCalls)
	}
	wantMove := map[string]interface{}{"target_team": testServiceTeamB, "escalation_policy": testServiceESP, "sla": sla}
	if !reflect.DeepEqual(move, wantMove) {
		t.Errorf("move body = %v, want %v", move, wantMove)
	}
	if d.Get("team_id") != testServiceTeamB {
		t.Errorf("team_id = %v, want the new team", d.Get("team_id"))
	}
}

// Resources under a service follow it to its new team; replacing them would
// delete integrations and issue new integration keys.
func TestServiceChildrenFollowTeamChange(t *testing.T) {
	children := map[string]map[string]interface{}{
		"zenduty_integrations":               {"service_id": testServiceID, "name": "datadog", "summary": "s", "application": testServiceESP},
		"zenduty_service_context":            {"service_id": testServiceID, "integration": testServiceESP},
		"zenduty_service_maintenance_window": {"service_id": testServiceID, "name": "w", "timezone": "UTC", "start_time": "2030-01-01 10:00", "end_time": "2030-01-01 12:00"},
	}
	provider := Provider()
	for name, attrs := range children {
		r := provider.ResourcesMap[name]
		seed := r.Data(nil)
		seed.SetId(testUUID3)
		seed.Set("team_id", testServiceTeamA)
		config := map[string]interface{}{"team_id": testServiceTeamB}
		for k, v := range attrs {
			if err := seed.Set(k, v); err != nil {
				t.Fatalf("%s: set %s: %v", name, k, err)
			}
			config[k] = v
		}
		diff, err := r.Diff(context.Background(), seed.State(), terraform.NewResourceConfigRaw(config), nil)
		if err != nil {
			t.Fatalf("%s: plan: %v", name, err)
		}
		if diff == nil || diff.RequiresNew() {
			t.Errorf("%s: diff = %v, want an in-place update of team_id", name, diff)
		}
	}
}

// -1 (never re-trigger) is a timeout in effect; 0 is none.
func TestServiceAcknowledgementTimeoutValues(t *testing.T) {
	for _, c := range []struct {
		timeout int
		enabled bool
	}{{0, false}, {-1, true}, {900, true}} {
		config := testServiceConfig(testServiceTeamA, map[string]interface{}{"acknowledgement_timeout": c.timeout})
		if diags := resourceServices().Validate(terraform.NewResourceConfigRaw(config)); diags.HasError() {
			t.Fatalf("timeout %d: %v", c.timeout, diags)
		}
		service, err := CreateServices(context.Background(), plannedData(t, resourceServices(), nil, config), nil)
		if err != nil {
			t.Fatal(err)
		}
		if service.AcknowledgmentTimeout != c.timeout || service.AcknowledgementTimeoutEnabled != c.enabled {
			t.Errorf("timeout %d: sent %d enabled %v, want enabled %v", c.timeout, service.AcknowledgmentTimeout, service.AcknowledgementTimeoutEnabled, c.enabled)
		}
	}
}

// Rules are sent only when the configuration has them (absent leaves the
// stored rules untouched), each with the field of its own mode.
func TestServiceAcknowledgementTimeoutRulesPayload(t *testing.T) {
	sent := func(config map[string]interface{}) interface{} {
		t.Helper()
		service, err := CreateServices(context.Background(), plannedData(t, resourceServices(), nil, config), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(service)
		var payload map[string]interface{}
		json.Unmarshal(body, &payload)
		return payload["acknowledgement_timeout_rules"]
	}

	if got := sent(testServiceConfig(testServiceTeamA, nil)); got != nil {
		t.Errorf("no rule blocks: sent %v, want the key left out", got)
	}

	urgency := testServiceConfig(testServiceTeamA, map[string]interface{}{"acknowledgement_timeout": -1, "acknowledgement_timeout_rules": []interface{}{
		map[string]interface{}{"mode": "urgency", "urgency": 1, "timeout": 900},
		map[string]interface{}{"mode": "urgency", "timeout": -1},
	}})
	want := []interface{}{
		map[string]interface{}{"mode": "urgency", "urgency": float64(1), "team_priority": nil, "timeout": float64(900)},
		map[string]interface{}{"mode": "urgency", "urgency": float64(0), "team_priority": nil, "timeout": float64(-1)},
	}
	if got := sent(urgency); !reflect.DeepEqual(got, want) {
		t.Errorf("urgency rules: sent %v\nwant %v", got, want)
	}

	priority := testServiceConfig(testServiceTeamA, map[string]interface{}{"acknowledgement_timeout_rules": []interface{}{
		map[string]interface{}{"mode": "priority", "team_priority": testServiceESP, "timeout": 1200},
	}})
	want = []interface{}{map[string]interface{}{"mode": "priority", "urgency": nil, "team_priority": testServiceESP, "timeout": float64(1200)}}
	if got := sent(priority); !reflect.DeepEqual(got, want) {
		t.Errorf("priority rules: sent %v\nwant %v", got, want)
	}
}

// The API rejects these at apply; the plan must reject them first.
func TestServiceAcknowledgementTimeoutRulesValidation(t *testing.T) {
	rule := func(mode string, extra map[string]interface{}) map[string]interface{} {
		r := map[string]interface{}{"mode": mode, "timeout": 900}
		for k, v := range extra {
			r[k] = v
		}
		return r
	}
	low, high := map[string]interface{}{"urgency": 0}, map[string]interface{}{"urgency": 1}
	p1 := map[string]interface{}{"team_priority": testServiceESP}
	cases := []struct {
		name    string
		rules   []interface{}
		wantErr string
	}{
		{"one rule per urgency", []interface{}{rule("urgency", low), rule("urgency", high)}, ""},
		{"priority rule", []interface{}{rule("priority", p1)}, ""},
		{"mixed modes", []interface{}{rule("urgency", low), rule("priority", p1)}, "must use the same mode"},
		{"priority without a priority", []interface{}{rule("priority", nil)}, "team_priority is required"},
		{"urgency with a priority", []interface{}{rule("urgency", p1)}, "team_priority cannot be set"},
		{"two rules for one urgency", []interface{}{rule("urgency", high), rule("urgency", high)}, "already has a rule"},
		{"two rules for one priority", []interface{}{rule("priority", p1), rule("priority", p1)}, "already has a rule"},
	}
	for _, c := range cases {
		config := testServiceConfig(testServiceTeamA, map[string]interface{}{"acknowledgement_timeout_rules": c.rules})
		_, err := resourceServices().Diff(context.Background(), nil, terraform.NewResourceConfigRaw(config), nil)
		if c.wantErr == "" {
			if err != nil {
				t.Errorf("%s: unexpected plan error: %v", c.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: plan error = %v, want it to contain %q", c.name, err, c.wantErr)
		}
	}
}

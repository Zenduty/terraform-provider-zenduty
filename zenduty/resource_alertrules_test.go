package zenduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func testAlertRuleConfig(extra map[string]interface{}) map[string]interface{} {
	config := map[string]interface{}{
		"description":    "rule",
		"rule_json":      `{"==":[1,1]}`,
		"team_id":        testUUID,
		"service_id":     testUUID2,
		"integration_id": testUUID3,
		"actions":        []interface{}{map[string]interface{}{"action_type": 3}},
	}
	for k, v := range extra {
		config[k] = v
	}
	return config
}

// On update the API numbers conditions itself and fails when a position is
// sent; on create it stores the position it is given.
func TestAlertRuleUpdateOmitsConditionPositions(t *testing.T) {
	conditions := []interface{}{
		map[string]interface{}{"alert_condition_type": 2, "alert_field": "summary", "pattern": "first"},
		map[string]interface{}{"alert_condition_type": 2, "alert_field": "message", "pattern": "second"},
	}
	var sent map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode %s body: %v", r.Method, err)
		}
		w.Write([]byte(`{"unique_id": "` + testUUID + `"}`))
	}))
	defer server.Close()
	meta := &Config{Token: "t", BaseURL: server.URL}

	positions := func() []interface{} {
		var got []interface{}
		for _, condition := range sent["conditions"].([]interface{}) {
			got = append(got, condition.(map[string]interface{})["position"])
		}
		return got
	}

	created := plannedData(t, resourceAlertRules(), nil, testAlertRuleConfig(map[string]interface{}{"conditions": conditions}))
	if diags := resourceCreateAlertRules(context.Background(), created, meta); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	if got := positions(); !reflect.DeepEqual(got, []interface{}{float64(1), float64(2)}) {
		t.Errorf("create positions = %v, want [1 2]", got)
	}

	updated := plannedData(t, resourceAlertRules(),
		testAlertRuleConfig(map[string]interface{}{"conditions": conditions}),
		testAlertRuleConfig(map[string]interface{}{"conditions": conditions, "description": "renamed"}),
	)
	if diags := resourceUpdateAlertRules(context.Background(), updated, meta); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	if got := positions(); !reflect.DeepEqual(got, []interface{}{nil, nil}) {
		t.Errorf("update positions = %v, want none sent", got)
	}
	if sent["description"] != "renamed" {
		t.Errorf("description = %v, want renamed", sent["description"])
	}
}

// The API ignores stop, rule_type and position on update, so changing one
// must plan a replacement instead of an update that does nothing.
func TestAlertRuleCreateOnlyFieldsForceReplacement(t *testing.T) {
	r := resourceAlertRules()
	prior := testAlertRuleConfig(map[string]interface{}{"stop": false, "rule_type": 0, "position": 1})
	for _, c := range []struct {
		field string
		value interface{}
	}{{"stop", true}, {"rule_type", 1}, {"position", 2}} {
		seed := r.Data(nil)
		seed.SetId(testUUID)
		for k, v := range prior {
			if err := seed.Set(k, v); err != nil {
				t.Fatalf("set %s: %v", k, err)
			}
		}
		config := testAlertRuleConfig(map[string]interface{}{c.field: c.value})
		diff, err := r.Diff(context.Background(), seed.State(), terraform.NewResourceConfigRaw(config), nil)
		if err != nil {
			t.Fatalf("%s: plan: %v", c.field, err)
		}
		if diff == nil || !diff.RequiresNew() {
			t.Errorf("%s: diff = %v, want a replacement", c.field, diff)
		}
	}
}

func TestExpandAlertRuleConditions(t *testing.T) {
	got := expandAlertRuleConditions([]interface{}{
		map[string]interface{}{"alert_condition_type": 2, "alert_field": "summary", "pattern": "CRITICAL"},
		map[string]interface{}{"alert_condition_type": 1, "alert_field": "alert_type", "pattern": ""},
	})
	want := []client.AlertRuleCondition{
		{AlertConditionType: 2, AlertField: "summary", Pattern: "CRITICAL", Position: 1},
		{AlertConditionType: 1, AlertField: "alert_type", Pattern: "", Position: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expandAlertRuleConditions() = %+v, want %+v", got, want)
	}
	if got := expandAlertRuleConditions(nil); len(got) != 0 {
		t.Errorf("expandAlertRuleConditions(nil) = %+v, want empty", got)
	}
}

func TestFlattenAlertRuleConditions(t *testing.T) {
	// API order is not guaranteed; flatten must return position order
	got := flattenAlertRuleConditions([]client.AlertRuleCondition{
		{UniqueID: "b", AlertConditionType: 1, AlertField: "alert_type", Pattern: "p2", Position: 2},
		{UniqueID: "a", AlertConditionType: 2, AlertField: "summary", Pattern: "p1", Position: 1},
	})
	want := []map[string]interface{}{
		{"unique_id": "a", "alert_condition_type": 2, "alert_field": "summary", "pattern": "p1"},
		{"unique_id": "b", "alert_condition_type": 1, "alert_field": "alert_type", "pattern": "p2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("flattenAlertRuleConditions() = %+v, want %+v", got, want)
	}
}

// is_enabled is sent only when the configuration sets it, so a rule switched
// off in the dashboard is not switched back on by an unrelated update.
func TestAlertRuleSendsEnabledOnlyWhenConfigured(t *testing.T) {
	cases := []struct {
		name  string
		extra map[string]interface{}
		want  interface{}
	}{
		{"unset", nil, nil},
		{"disabled", map[string]interface{}{"is_enabled": false}, false},
		{"enabled", map[string]interface{}{"is_enabled": true}, true},
	}
	for _, c := range cases {
		d := plannedData(t, resourceAlertRules(), nil, testAlertRuleConfig(c.extra))
		rule, diags := ValidateAncCreateAlertRules(context.Background(), d, nil)
		if diags.HasError() {
			t.Fatalf("%s: %v", c.name, diags)
		}
		body, _ := json.Marshal(rule)
		var sent map[string]interface{}
		json.Unmarshal(body, &sent)
		if got := sent["is_enabled"]; got != c.want {
			t.Errorf("%s: is_enabled = %v, want %v", c.name, got, c.want)
		}
	}
}

package zenduty

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// The Zenduty API permits unnamed layers and overrides (reads return
// name: "" for them), so building the create payload must not reject them —
// otherwise imported schedules with unnamed layers could never be applied.
func TestBuildScheduleLayerAllowsEmptyName(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceSchedules().Schema, map[string]interface{}{
		"name":      "primary",
		"team_id":   "e09a815d-5c23-4575-a346-e25bdbd4dbdb",
		"time_zone": "UTC",
		"layers": []interface{}{
			map[string]interface{}{
				"name":                "",
				"shift_length":        86400,
				"rotation_start_time": "2022-11-26 21:31",
				"users":               []interface{}{"someuser"},
			},
		},
	})

	layers, diags := buildScheduleLayer(context.Background(), d, "UTC")
	if diags.HasError() {
		t.Fatalf("buildScheduleLayer returned error for empty layer name: %v", diags)
	}
	if len(layers) != 1 {
		t.Fatalf("expected 1 layer, got %d", len(layers))
	}
	if layers[0].Name != "" {
		t.Errorf("expected empty layer name to pass through, got %q", layers[0].Name)
	}
	if layers[0].ShiftLength != 86400 {
		t.Errorf("shift_length = %d, want 86400", layers[0].ShiftLength)
	}
}

func TestCarryUniqueIDs(t *testing.T) {
	row := func(name, id string) interface{} {
		return map[string]interface{}{"name": name, "unique_id": id}
	}
	byName := func(m map[string]interface{}) string { return m["name"].(string) }
	cases := []struct {
		name    string
		prior   []interface{}
		planned []interface{}
		want    []string
	}{
		{"create", nil, []interface{}{row("a", "")}, []string{""}},
		{"unchanged", []interface{}{row("a", "1"), row("b", "2")}, []interface{}{row("a", ""), row("b", "")}, []string{"1", "2"}},
		// removing the first row must not hand its id to the next one
		{"first removed", []interface{}{row("a", "1"), row("b", "2")}, []interface{}{row("b", "")}, []string{"2"}},
		{"inserted in front", []interface{}{row("a", "1")}, []interface{}{row("new", ""), row("a", "")}, []string{"", "1"}},
		{"reordered", []interface{}{row("a", "1"), row("b", "2")}, []interface{}{row("b", ""), row("a", "")}, []string{"2", "1"}},
		// a rename keeps the row at that position
		{"renamed", []interface{}{row("a", "1"), row("b", "2")}, []interface{}{row("a", ""), row("c", "")}, []string{"1", "2"}},
		{"unnamed pair by position", []interface{}{row("", "1"), row("", "2")}, []interface{}{row("", ""), row("", ""), row("", "")}, []string{"1", "2", ""}},
		{"duplicate names pair by position", []interface{}{row("a", "1"), row("a", "2")}, []interface{}{row("a", ""), row("a", "")}, []string{"1", "2"}},
	}
	for _, c := range cases {
		if got := carryUniqueIDs(c.prior, c.planned, byName); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ids = %v, want %v", c.name, got, c.want)
		}
	}
}

// fakeScheduleAPI serves current on GET and records the PATCH body.
func fakeScheduleAPI(t *testing.T, current string, patched *map[string]interface{}) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(current))
		case http.MethodPatch:
			if err := json.NewDecoder(r.Body).Decode(patched); err != nil {
				t.Errorf("decode PATCH body: %v", err)
			}
			w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// testScheduleLayer is a layer as it sits in state (with id) or in the
// configuration (id empty, so the computed attribute is left out).
func testScheduleLayer(name, id string) map[string]interface{} {
	layer := map[string]interface{}{
		"name":                name,
		"shift_length":        86400,
		"rotation_start_time": "2022-11-26 21:31",
		"users":               []interface{}{testUsername},
	}
	if id != "" {
		layer["unique_id"] = id
	}
	return layer
}

func testScheduleConfig(extra map[string]interface{}) map[string]interface{} {
	config := map[string]interface{}{"name": "primary", "team_id": testUUID, "time_zone": "UTC"}
	for k, v := range extra {
		config[k] = v
	}
	return config
}

// The API deactivates every layer and deletes every override whose unique_id
// is missing from an update, so an update must send the ids of the rows it
// keeps and only drop the ones removed from the configuration.
func TestScheduleUpdateKeepsLayerAndOverrideIDs(t *testing.T) {
	override := func(id string) map[string]interface{} {
		o := map[string]interface{}{"name": "cover", "user": testUsername, "start_time": "2030-01-01 10:00", "end_time": "2030-01-02 10:00"}
		if id != "" {
			o["unique_id"] = id
		}
		return o
	}
	// the configuration drops the first layer and leaves the rest as it was
	d := plannedData(t, resourceSchedules(),
		testScheduleConfig(map[string]interface{}{
			"layers":    []interface{}{testScheduleLayer("day", "layer-day"), testScheduleLayer("night", "layer-night")},
			"overrides": []interface{}{override("override-1")},
		}),
		testScheduleConfig(map[string]interface{}{
			"layers":    []interface{}{testScheduleLayer("night", "")},
			"overrides": []interface{}{override("")},
		}),
	)

	var patched map[string]interface{}
	server := fakeScheduleAPI(t, `{}`, &patched)
	if diags := resourceUpdateSchedule(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}

	layers := patched["layers"].([]interface{})
	if len(layers) != 1 {
		t.Fatalf("layers = %v, want 1", layers)
	}
	layer := layers[0].(map[string]interface{})
	if layer["unique_id"] != "layer-night" {
		t.Errorf("layer unique_id = %v, want layer-night", layer["unique_id"])
	}
	// both keys must be present, or a layer updated in place keeps its old values
	if v, ok := layer["rotation_end_time"]; !ok || v != nil {
		t.Errorf("rotation_end_time = %v (present %v), want null", v, ok)
	}
	if layer["restriction_type"] != float64(0) {
		t.Errorf("restriction_type = %v, want 0", layer["restriction_type"])
	}

	overrides := patched["overrides"].([]interface{})
	if len(overrides) != 1 || overrides[0].(map[string]interface{})["unique_id"] != "override-1" {
		t.Errorf("overrides = %v, want the stored override with its unique_id", overrides)
	}
}

// With no overrides block the resource does not manage overrides, so an
// update must send back what the schedule has now, untouched.
func TestScheduleUpdateLeavesUnmanagedOverrides(t *testing.T) {
	d := plannedData(t, resourceSchedules(),
		testScheduleConfig(map[string]interface{}{"layers": []interface{}{testScheduleLayer("day", "layer-day")}}),
		testScheduleConfig(map[string]interface{}{"layers": []interface{}{testScheduleLayer("day", "")}, "name": "renamed"}),
	)

	current := `{"unique_id": "` + testUUID2 + `", "name": "primary", "overrides": [
		{"unique_id": "override-1", "name": "sick cover", "user": "` + testUsername + `",
		 "start_time": "2030-01-01T10:00:37Z", "end_time": "2030-01-02T10:00:00Z", "schedule_layer": "layer-day"},
		{"unique_id": "override-2", "name": "", "user": "` + testUsername + `",
		 "start_time": "2020-01-01T10:00:00Z", "end_time": null, "schedule_layer": null}]}`
	var patched map[string]interface{}
	server := fakeScheduleAPI(t, current, &patched)
	if diags := resourceUpdateSchedule(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}

	want := []interface{}{
		map[string]interface{}{"unique_id": "override-1", "name": "sick cover", "user": testUsername,
			"start_time": "2030-01-01T10:00:37Z", "end_time": "2030-01-02T10:00:00Z"},
		// an override stored without an end is sent back without one
		map[string]interface{}{"unique_id": "override-2", "name": "", "user": testUsername,
			"start_time": "2020-01-01T10:00:00Z"},
	}
	if !reflect.DeepEqual(patched["overrides"], want) {
		t.Errorf("overrides = %v\nwant %v", patched["overrides"], want)
	}
	if patched["name"] != "renamed" {
		t.Errorf("name = %v, want renamed", patched["name"])
	}
}

// A schedule with no overrides must send an empty list, not null.
func TestScheduleUpdateSendsEmptyOverrideList(t *testing.T) {
	d := plannedData(t, resourceSchedules(), testScheduleConfig(nil), testScheduleConfig(map[string]interface{}{"name": "renamed"}))
	var patched map[string]interface{}
	server := fakeScheduleAPI(t, `{"overrides": []}`, &patched)
	if diags := resourceUpdateSchedule(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	if overrides, ok := patched["overrides"].([]interface{}); !ok || len(overrides) != 0 {
		t.Errorf("overrides = %#v, want an empty list", patched["overrides"])
	}
}

// A standalone override is sent in UTC with its layer, and read back into the
// configured time zone.
func TestScheduleOverrideCreateConvertsTimesAndSendsLayer(t *testing.T) {
	var posted map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantPath := "/api/v2/account/teams/" + testUUID + "/schedules/" + testUUID2 + "/overrides/"
		switch {
		case r.Method == http.MethodPost && r.URL.Path == wantPath:
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Errorf("decode POST body: %v", err)
			}
			w.Write([]byte(`{"unique_id": "` + testUUID3 + `"}`))
		case r.Method == http.MethodGet && r.URL.Path == wantPath+testUUID3+"/":
			w.Write([]byte(`{"unique_id": "` + testUUID3 + `", "name": "cover", "user": "` + testUsername + `",
				"start_time": "2030-01-01T04:30:00Z", "end_time": "2030-01-02T04:30:00Z", "schedule_layer": "` + testUUID + `"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	d := plannedData(t, resourceScheduleOverride(), nil, map[string]interface{}{
		"team_id": testUUID, "schedule_id": testUUID2, "user": testUsername, "name": "cover",
		"start_time": "2030-01-01 10:00", "end_time": "2030-01-02 10:00", "time_zone": "Asia/Kolkata",
		"schedule_layer": testUUID,
	})
	if diags := resourceCreateScheduleOverride(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	want := map[string]interface{}{
		"name": "cover", "user": testUsername, "schedule_layer": testUUID,
		"start_time": "2030-01-01T04:30:00Z", "end_time": "2030-01-02T04:30:00Z",
	}
	if !reflect.DeepEqual(posted, want) {
		t.Errorf("posted = %v\nwant %v", posted, want)
	}
	if d.Id() != testUUID3 || d.Get("start_time") != "2030-01-01 10:00" || d.Get("end_time") != "2030-01-02 10:00" || d.Get("schedule_layer") != testUUID {
		t.Errorf("state = id %q start %v end %v layer %v", d.Id(), d.Get("start_time"), d.Get("end_time"), d.Get("schedule_layer"))
	}
}

// An inline override always sends its layer, so removing schedule_layer turns
// it back into a schedule-wide override.
func TestScheduleInlineOverrideSendsLayer(t *testing.T) {
	override := func(layer string) map[string]interface{} {
		o := map[string]interface{}{"name": "cover", "user": testUsername, "start_time": "2030-01-01 10:00", "end_time": "2030-01-02 10:00"}
		if layer != "" {
			o["schedule_layer"] = layer
		}
		return o
	}
	for _, c := range []struct{ configured, want string }{{testUUID3, testUUID3}, {"", ""}} {
		d := plannedData(t, resourceSchedules(),
			testScheduleConfig(map[string]interface{}{"overrides": []interface{}{override(testUUID3)}}),
			testScheduleConfig(map[string]interface{}{"overrides": []interface{}{override(c.configured)}, "name": "renamed"}),
		)
		var patched map[string]interface{}
		server := fakeScheduleAPI(t, `{}`, &patched)
		if diags := resourceUpdateSchedule(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
			t.Fatalf("update failed: %v", diags)
		}
		got := patched["overrides"].([]interface{})[0].(map[string]interface{})["schedule_layer"]
		if got != c.want {
			t.Errorf("configured layer %q: sent %v, want %q", c.configured, got, c.want)
		}
	}
}

// shift_time_in_dst is sent only when the configuration sets it; otherwise
// the schedule keeps what it has.
func TestScheduleSendsDSTOnlyWhenConfigured(t *testing.T) {
	for _, c := range []struct {
		extra map[string]interface{}
		want  interface{}
	}{{nil, nil}, {map[string]interface{}{"shift_time_in_dst": false}, false}} {
		d := plannedData(t, resourceSchedules(), nil, testScheduleConfig(c.extra))
		schedule, diags := createSchedule(context.Background(), d, nil)
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		body, _ := json.Marshal(schedule)
		var sent map[string]interface{}
		json.Unmarshal(body, &sent)
		if got := sent["shift_time_in_dst"]; got != c.want {
			t.Errorf("config %v: shift_time_in_dst = %v, want %v", c.extra, got, c.want)
		}
	}
}

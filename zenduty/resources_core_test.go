package zenduty

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// Attributes the API cannot change in place must plan a replacement instead
// of an update the API rejects or silently ignores.
func TestImmutableAttributesForceReplacement(t *testing.T) {
	cases := []struct {
		name     string
		resource *schema.Resource
		prior    map[string]interface{}
		config   map[string]interface{}
	}{
		{
			"member user", resourceMembers(),
			map[string]interface{}{"team": testUUID, "user": testUsername, "role": 2},
			map[string]interface{}{"team": testUUID, "user": "2cd4b3f5-5f4c-4d1e-9c2a-0", "role": 2},
		},
		{
			"user email", resourceUser(),
			map[string]interface{}{"first_name": "Ada", "last_name": "Lovelace", "email": "old@example.com", "role": 3},
			map[string]interface{}{"first_name": "Ada", "last_name": "Lovelace", "email": "new@example.com", "role": 3},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			seed := c.resource.Data(nil)
			seed.SetId(testUUID2)
			for k, v := range c.prior {
				if err := seed.Set(k, v); err != nil {
					t.Fatalf("set %s: %v", k, err)
				}
			}
			diff, err := c.resource.Diff(context.Background(), seed.State(), terraform.NewResourceConfigRaw(c.config), nil)
			if err != nil {
				t.Fatalf("plan: %v", err)
			}
			if diff == nil || !diff.RequiresNew() {
				t.Fatalf("diff = %v, want a replacement", diff)
			}
		})
	}
}

// The API creates an incident as the token owner and falls back to the
// service's escalation policy, so neither argument may be required, and a new
// user value must not replace (re-create) the incident.
func TestIncidentUserAndEscalationPolicyAreOptional(t *testing.T) {
	r := resourceIncidents()
	config := map[string]interface{}{"service": testUUID, "title": "db down", "summary": "primary is unreachable"}
	if diags := r.Validate(terraform.NewResourceConfigRaw(config)); diags.HasError() {
		t.Fatalf("unexpected validation error: %v", diags)
	}

	seed := r.Data(nil)
	seed.SetId("42")
	for k, v := range config {
		seed.Set(k, v)
	}
	seed.Set("escalation_policy", testUUID2)
	config["user"] = testUsername
	diff, err := r.Diff(context.Background(), seed.State(), terraform.NewResourceConfigRaw(config), nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if diff != nil && diff.RequiresNew() {
		t.Fatalf("diff = %v, want no replacement", diff)
	}
}

// description is optional in the API.
func TestPostIncidentTaskDescriptionIsOptional(t *testing.T) {
	config := map[string]interface{}{"team_id": testUUID, "title": "write the postmortem"}
	if diags := resourcePostIncidentTasks().Validate(terraform.NewResourceConfigRaw(config)); diags.HasError() {
		t.Fatalf("unexpected validation error: %v", diags)
	}
}

// The API drops unknown permission keys without an error, so the plan checks
// them against the catalogue, and skips the check when it cannot be read.
func TestPermissionKeysAreCheckedAgainstCatalogue(t *testing.T) {
	catalogueStatus := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/permissions/" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.WriteHeader(catalogueStatus)
		w.Write([]byte(`{"api_permissions":["incident_read","incident_write"],"api_teams_permissions":["incident_read"]}`))
	}))
	defer server.Close()
	meta := &Config{Token: "t", BaseURL: server.URL}

	plan := func(r *schema.Resource, config map[string]interface{}, meta interface{}) error {
		_, err := r.Diff(context.Background(), nil, terraform.NewResourceConfigRaw(config), meta)
		return err
	}
	role := func(permissions ...interface{}) map[string]interface{} {
		return map[string]interface{}{"name": "role", "description": "d", "permissions": permissions}
	}
	team := func(permissions ...interface{}) map[string]interface{} {
		return map[string]interface{}{"team_id": testUUID, "permissions": permissions}
	}

	if err := plan(resourceAccountRole(), role("incident_read", "incident_write"), meta); err != nil {
		t.Errorf("known role permissions: %v", err)
	}
	if err := plan(resourceAccountRole(), role("incident_read", "incident_wirte"), meta); err == nil || !strings.Contains(err.Error(), "incident_wirte") {
		t.Errorf("role typo: error = %v, want it to name incident_wirte", err)
	}
	// valid for a role, not for a team
	if err := plan(resourceTeamLevelPermissions(), team("incident_write"), meta); err == nil || !strings.Contains(err.Error(), "incident_write") {
		t.Errorf("team permission outside the team list: error = %v", err)
	}
	if err := plan(resourceTeamLevelPermissions(), team("incident_read"), meta); err != nil {
		t.Errorf("known team permission: %v", err)
	}

	// no provider configuration (validate) and an unreadable catalogue must not fail the plan
	if err := plan(resourceAccountRole(), role("incident_wirte"), nil); err != nil {
		t.Errorf("without provider meta: %v", err)
	}
	catalogueStatus = http.StatusNotFound
	if err := plan(resourceAccountRole(), role("incident_wirte"), meta); err != nil {
		t.Errorf("unreadable catalogue: %v", err)
	}
}

// The API answers a create for an existing name with the existing priority,
// so the provider must refuse instead of adopting it.
func TestPriorityCreateRefusesExistingName(t *testing.T) {
	posted := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Write([]byte(`[{"unique_id": "` + testUUID2 + `", "name": "P1", "description": "", "color": "red"}]`))
		case http.MethodPost:
			posted = true
			w.Write([]byte(`{"unique_id": "` + testUUID3 + `", "name": "P2"}`))
		}
	}))
	defer server.Close()
	meta := &Config{Token: "t", BaseURL: server.URL}

	d := plannedData(t, resourcePriority(), nil, map[string]interface{}{"name": "P1", "team_id": testUUID})
	diags := resourceCreatePriority(context.Background(), d, meta)
	if !diags.HasError() || !strings.Contains(diags[0].Summary, testUUID+"/"+testUUID2) {
		t.Fatalf("diags = %v, want an error with the import id", diags)
	}
	if posted || d.Id() != "" {
		t.Errorf("an existing name must not be created or adopted (posted %v, id %q)", posted, d.Id())
	}

	d = plannedData(t, resourcePriority(), nil, map[string]interface{}{"name": "P2", "team_id": testUUID})
	if diags := resourceCreatePriority(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("new name: %v", diags)
	}
	if !posted || d.Id() != testUUID3 {
		t.Errorf("new name must be created (posted %v, id %q)", posted, d.Id())
	}
}

// The template in the configuration is attached; removing it detaches.
func TestMaintenanceWindowTemplate(t *testing.T) {
	base := func(extra map[string]interface{}) map[string]interface{} {
		config := map[string]interface{}{
			"team_id": testUUID, "name": "window", "timezone": "UTC",
			"start_time": "2030-01-01 10:00", "end_time": "2030-01-01 12:00",
			"services": []interface{}{testUUID2},
		}
		for k, v := range extra {
			config[k] = v
		}
		return config
	}
	attached := base(map[string]interface{}{"maintenance_template": testUUID3})
	cases := []struct {
		name   string
		prior  map[string]interface{}
		config map[string]interface{}
		want   string
	}{
		{"new window without a template", nil, base(nil), ""},
		{"new window with a template", nil, attached, testUUID3},
		{"unchanged template is sent again", attached, base(map[string]interface{}{"maintenance_template": testUUID3, "name": "renamed"}), testUUID3},
		{"removing it detaches", attached, base(nil), ""},
	}
	for _, c := range cases {
		d := plannedData(t, resourceMaintenanceWindow(), c.prior, c.config)
		window, diags := ValidateMaintenanceWindow(context.Background(), d, nil)
		if diags.HasError() {
			t.Fatalf("%s: %v", c.name, diags)
		}
		if window.MaintenanceTemplate == nil || *window.MaintenanceTemplate != c.want {
			t.Errorf("%s: maintenance_template = %v, want %q", c.name, window.MaintenanceTemplate, c.want)
		}
	}
}

// Changing the trigger on an existing heartbeat rotates the key once and
// plans the ping URL and email as unknown; a new heartbeat is not rotated.
func TestHeartbeatPingKeyRotation(t *testing.T) {
	rotations := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/rotate_ping_key/") {
			rotations++
		}
		w.Write([]byte(`{"unique_id": "` + testUUID2 + `", "name": "hb", "interval_seconds": 60, "ping_url": "https://example.com/new"}`))
	}))
	defer server.Close()
	meta := &Config{Token: "t", BaseURL: server.URL}
	config := func(trigger string) map[string]interface{} {
		c := map[string]interface{}{"service_id": testUUID, "name": "hb", "interval_seconds": 60}
		if trigger != "" {
			c["ping_key_rotation_trigger"] = trigger
		}
		return c
	}
	r := resourceHeartbeat()

	created := plannedData(t, r, nil, config("1"))
	if diags := resourceCreateHeartbeat(context.Background(), created, meta); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	unchanged := plannedData(t, r, config("1"), config("1"))
	if diags := resourceUpdateHeartbeat(context.Background(), unchanged, meta); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	if rotations != 0 {
		t.Fatalf("rotations = %d, want none without a trigger change", rotations)
	}

	prior := config("1")
	prior["ping_url"] = "https://example.com/old"
	seed := r.Data(nil)
	seed.SetId(testUUID2)
	for k, v := range prior {
		seed.Set(k, v)
	}
	diff, err := r.Diff(context.Background(), seed.State(), terraform.NewResourceConfigRaw(config("2")), nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if attr := diff.Attributes["ping_url"]; attr == nil || !attr.NewComputed {
		t.Errorf("ping_url diff = %+v, want it planned as not known yet", attr)
	}

	rotated := plannedData(t, r, prior, config("2"))
	if diags := resourceUpdateHeartbeat(context.Background(), rotated, meta); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	if rotations != 1 || rotated.Get("ping_url") != "https://example.com/new" {
		t.Errorf("rotations = %d, ping_url = %v", rotations, rotated.Get("ping_url"))
	}
}

// fakeIncidentAPI records every write to an incident and serves a fixed read.
type fakeIncidentAPI struct {
	writes []string // "METHOD path body"
	tags   string   // JSON list served for GET .../tags/
}

func (f *fakeIncidentAPI) server(t *testing.T) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			body, _ := io.ReadAll(r.Body)
			f.writes = append(f.writes, r.Method+" "+r.URL.Path+" "+string(body))
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/tags/") {
			w.Write([]byte(f.tags))
			return
		}
		w.Write([]byte(`{"incident_number": 42, "unique_id": "` + testUUID3 + `", "status": 1, "title": "db down", "summary": "s"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func testIncidentConfig(extra map[string]interface{}) map[string]interface{} {
	config := map[string]interface{}{"service": testUUID, "title": "db down", "summary": "primary is unreachable"}
	for k, v := range extra {
		config[k] = v
	}
	return config
}

// The optional create fields reach the API only when the configuration sets
// them, so the service's own defaults apply otherwise.
func TestIncidentCreateSendsOptionalFields(t *testing.T) {
	api := &fakeIncidentAPI{}
	meta := &Config{Token: "t", BaseURL: api.server(t).URL}

	d := plannedData(t, resourceIncidents(), nil, testIncidentConfig(nil))
	if diags := resourceIncidentsCreate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	if want := `POST /api/incidents/ {"service":"` + testUUID + `","escalation_policy":"","user":"","title":"db down","summary":"primary is unreachable"}`; len(api.writes) != 1 || api.writes[0] != want {
		t.Errorf("plain create: writes = %v\nwant %v", api.writes, want)
	}
	if d.Id() != "42" || d.Get("unique_id") != testUUID3 {
		t.Errorf("id = %q unique_id = %v", d.Id(), d.Get("unique_id"))
	}

	api.writes = nil
	d = plannedData(t, resourceIncidents(), nil, testIncidentConfig(map[string]interface{}{
		"assigned_to": testUsername, "team_priority": testUUID2, "sla": testUUID3, "incident_type_id": testUUID,
		"custom_fields": `{"custom_field_7": "eu"}`, "tags": []interface{}{testUUID2},
	}))
	if diags := resourceIncidentsCreate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	var sent map[string]interface{}
	json.Unmarshal([]byte(strings.SplitN(api.writes[0], " ", 3)[2]), &sent)
	for key, want := range map[string]interface{}{"assigned_to": testUsername, "team_priority": testUUID2, "sla": testUUID3, "incident_type_id": testUUID} {
		if sent[key] != want {
			t.Errorf("%s = %v, want %v", key, sent[key], want)
		}
	}
	if fields, _ := sent["custom_fields"].(map[string]interface{}); fields["custom_field_7"] != "eu" {
		t.Errorf("custom_fields = %v", sent["custom_fields"])
	}
	if tags, _ := sent["tags"].([]interface{}); len(tags) != 1 || tags[0] != testUUID2 {
		t.Errorf("tags = %v", sent["tags"])
	}
}

// An update sends only what changed (re-sending the escalation policy or the
// assignee would notify people again), merges custom fields through their own
// endpoint, and adds and removes tags to match the configuration.
func TestIncidentUpdateSendsOnlyChanges(t *testing.T) {
	api := &fakeIncidentAPI{tags: `[
		{"unique_id": "attach-old", "team_tag": "` + testUUID + `"},
		{"unique_id": "attach-kept", "team_tag": "` + testUUID2 + `"}]`}
	meta := &Config{Token: "t", BaseURL: api.server(t).URL}

	prior := testIncidentConfig(map[string]interface{}{
		"escalation_policy": testUUID2, "assigned_to": testUsername,
		"custom_fields": `{"custom_field_7":"eu","custom_field_9":1}`,
		"tags":          []interface{}{testUUID, testUUID2},
	})
	config := testIncidentConfig(map[string]interface{}{
		"title": "db is down", "escalation_policy": testUUID2, "assigned_to": testUsername,
		"custom_fields": `{"custom_field_7": "us"}`,
		"tags":          []interface{}{testUUID2, testUUID3},
	})
	d := plannedData(t, resourceIncidents(), prior, config)
	d.SetId("42")
	if diags := resourceIncidentUpdate(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	want := []string{
		`PATCH /api/incidents/42/ {"title":"db is down"}`,
		`PATCH /api/incidents/42/custom_fields/ {"custom_fields":{"custom_field_7":"us"}}`,
		`DELETE /api/incidents/42/tags/attach-old/ `,
		`POST /api/incidents/42/tags/ {"team_tag":"` + testUUID3 + `"}`,
	}
	if strings.Join(api.writes, "\n") != strings.Join(want, "\n") {
		t.Errorf("writes:\n%s\nwant:\n%s", strings.Join(api.writes, "\n"), strings.Join(want, "\n"))
	}
}

// Custom field values the configuration does not name stay as they are, so a
// stored object with more keys is not a diff; a different value is.
func TestSuppressJSONSubsetDiffs(t *testing.T) {
	stored := `{"custom_field_7":"eu","custom_field_9":1}`
	cases := []struct {
		config string
		want   bool
	}{
		{`{"custom_field_7": "eu"}`, true},
		{`{"custom_field_9": 1, "custom_field_7": "eu"}`, true},
		{`{"custom_field_7": "us"}`, false},
		{`{"custom_field_8": "eu"}`, false},
		{`not json`, false},
	}
	for _, c := range cases {
		if got := suppressJSONSubsetDiffs("custom_fields", stored, c.config, nil); got != c.want {
			t.Errorf("config %s: suppressed = %v, want %v", c.config, got, c.want)
		}
	}
}

// Linked incidents and postmortems are synced to the configuration: missing
// links are created and extra ones removed; an attribute that did not change
// is not touched.
func TestPostIncidentTaskLinksSync(t *testing.T) {
	var writes []string
	base := "/api/account/teams/" + testUUID + "/post_incident_tasks/" + testUUID2 + "/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			body, _ := io.ReadAll(r.Body)
			writes = append(writes, r.Method+" "+strings.TrimPrefix(r.URL.Path, base)+" "+string(body))
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base+"incidents/":
			w.Write([]byte(`{"next": null, "results": [
				{"unique_id": "link-old", "incident": "incident-old"},
				{"unique_id": "link-kept", "incident": "incident-kept"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == base+"postmortems/":
			w.Write([]byte(`{"next": null, "results": [{"unique_id": "link-pm", "team_postmortem": "postmortem-1"}]}`))
		default:
			w.Write([]byte(`{"unique_id": "` + testUUID2 + `", "title": "task"}`))
		}
	}))
	defer server.Close()

	task := func(extra map[string]interface{}) map[string]interface{} {
		config := map[string]interface{}{"team_id": testUUID, "title": "task"}
		for k, v := range extra {
			config[k] = v
		}
		return config
	}
	d := plannedData(t, resourcePostIncidentTasks(),
		task(map[string]interface{}{"incidents": []interface{}{"incident-old", "incident-kept"}, "postmortems": []interface{}{"postmortem-1"}}),
		task(map[string]interface{}{"incidents": []interface{}{"incident-kept", "incident-new"}}),
	)
	if diags := resourceUpdatePostIncidentTasks(context.Background(), d, &Config{Token: "t", BaseURL: server.URL}); diags.HasError() {
		t.Fatalf("update failed: %v", diags)
	}
	want := []string{
		`DELETE incidents/link-old/ `,
		`POST incidents/ {"incident":"incident-new"}`,
	}
	// the first write is the task update itself
	if got := writes[1:]; strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("link writes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// postmortems were not in the new configuration: left alone, read back
	if got := d.Get("postmortems").(*schema.Set).List(); len(got) != 1 || got[0] != "postmortem-1" {
		t.Errorf("postmortems = %v", got)
	}
}

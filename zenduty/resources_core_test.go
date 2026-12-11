package zenduty

import (
	"context"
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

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

// Each new resource sends its configuration to the documented endpoint, reads
// it back into state, updates in place and deletes at the right address.
func TestNewResourcesRoundTrip(t *testing.T) {
	team := "/api/account/teams/" + testUUID + "/"
	cases := []struct {
		name       string
		resource   *schema.Resource
		config     map[string]interface{}
		collection string                 // where the create goes
		created    map[string]interface{} // the body of the create
		change     map[string]interface{} // applied on top of config for the update; nil when there is no update
		updated    map[string]interface{} // the body of the update
		deleteAt   string                 // "" for collection + id + "/"
		listRead   bool                   // read through the list: the API forbids the detail GET
	}{
		{
			name:       "notification_rule_template",
			resource:   resourceNotificationRuleTemplate(),
			config:     map[string]interface{}{"urgency": 1, "contact_type": 2, "start_delay": 5},
			collection: "/api/account/notification-rule-templates/",
			created:    map[string]interface{}{"urgency": 1.0, "contact_type": 2.0, "start_delay": 5.0},
			change:     map[string]interface{}{"start_delay": 0},
			// start_delay 0 must still be sent: the API needs it on every write
			updated: map[string]interface{}{"urgency": 1.0, "contact_type": 2.0, "start_delay": 0.0},
		},
		{
			name:       "restricted_email_domain",
			resource:   resourceRestrictedEmailDomain(),
			config:     map[string]interface{}{"domain": "example.com", "is_enabled": true, "user_invite_restricted": true},
			collection: "/api/account/restricted_email_domains/",
			created: map[string]interface{}{"domain": "example.com", "is_enabled": true, "user_invite_restricted": true,
				"stakeholder_comms_restricted": false, "outgoing_comms_restricted": false, "user_profile_restricted": false},
			change: map[string]interface{}{"is_enabled": false},
			// the id in the body keeps the API from refusing the update as a duplicate of itself
			updated: map[string]interface{}{"unique_id": testUUID3, "domain": "example.com", "is_enabled": false, "user_invite_restricted": true,
				"stakeholder_comms_restricted": false, "outgoing_comms_restricted": false, "user_profile_restricted": false},
		},
		{
			name:       "team_stakeholder_template",
			resource:   resourceTeamStakeholderTemplate(),
			config:     map[string]interface{}{"team_id": testUUID, "title": "Outage", "subject": "We are on it", "template": "body"},
			collection: team + "custom_stakeholder/",
			created:    map[string]interface{}{"title": "Outage", "subject": "We are on it", "template": "body"},
			change:     map[string]interface{}{"template": ""},
			updated:    map[string]interface{}{"title": "Outage", "subject": "We are on it", "template": ""},
		},
		{
			name:       "postmortem_template",
			resource:   resourcePostmortemTemplate(),
			config:     map[string]interface{}{"team_id": testUUID, "title": "Default", "template": "# Summary", "is_active": true},
			collection: team + "custom_postmortem/",
			created:    map[string]interface{}{"title": "Default", "template": "# Summary", "is_active": true},
			change:     map[string]interface{}{"is_active": false},
			updated:    map[string]interface{}{"title": "Default", "template": "# Summary", "is_active": false},
		},
		{
			name:       "postmortem_field",
			resource:   resourcePostmortemField(),
			config:     map[string]interface{}{"field_name": "Region"},
			collection: "/api/postmortem/account_level_field/",
			created:    map[string]interface{}{"field_name": "Region", "field_type": 0.0, "max_characters": 256.0},
			change:     map[string]interface{}{"field_type": 2},
			updated:    map[string]interface{}{"field_name": "Region", "field_type": 2.0, "max_characters": 256.0},
			listRead:   true,
		},
		{
			name:       "postmortem_required_field",
			resource:   resourcePostmortemRequiredField(),
			config:     map[string]interface{}{"team_id": testUUID, "field": testUUID2},
			collection: team + "team_required_field/",
			created:    map[string]interface{}{"custom_pm_template": testUUID2},
			// the API deletes a requirement by the id of the field, not its own
			deleteAt: team + "team_required_field/" + testUUID2 + "/",
			listRead: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			stored := map[string]interface{}{}
			var sent map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method+" "+r.URL.Path)
				if r.Method == http.MethodPost || r.Method == http.MethodPatch {
					sent = map[string]interface{}{}
					if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
						t.Errorf("decode %s body: %v", r.Method, err)
					}
					for k, v := range sent {
						stored[k] = v
					}
					stored["unique_id"] = testUUID3
				}
				if r.Method == http.MethodGet && r.URL.Path == c.collection {
					json.NewEncoder(w).Encode([]interface{}{stored})
					return
				}
				json.NewEncoder(w).Encode(stored)
			}))
			defer server.Close()
			meta := &Config{Token: "t", BaseURL: server.URL}
			ctx := context.Background()
			item := c.collection + testUUID3 + "/"
			read := "GET " + item
			if c.listRead {
				read = "GET " + c.collection
			}

			d := plannedData(t, c.resource, nil, c.config)
			if diags := c.resource.CreateContext(ctx, d, meta); diags.HasError() {
				t.Fatalf("create failed: %v", diags)
			}
			if !reflect.DeepEqual(sent, c.created) {
				t.Errorf("create body = %v\nwant %v", sent, c.created)
			}
			if want := []string{"POST " + c.collection, read}; !reflect.DeepEqual(calls, want) {
				t.Errorf("create calls = %v, want %v", calls, want)
			}
			if d.Id() != testUUID3 {
				t.Errorf("id = %q, want %q", d.Id(), testUUID3)
			}
			// what was read back matches what was configured
			for key, want := range c.config {
				if got := d.Get(key); !reflect.DeepEqual(got, want) {
					t.Errorf("state %s = %v, want %v", key, got, want)
				}
			}

			if c.change != nil {
				config := map[string]interface{}{}
				for k, v := range c.config {
					config[k] = v
				}
				for k, v := range c.change {
					config[k] = v
				}
				calls = nil
				d = plannedData(t, c.resource, c.config, config)
				d.SetId(testUUID3)
				if diags := c.resource.UpdateContext(ctx, d, meta); diags.HasError() {
					t.Fatalf("update failed: %v", diags)
				}
				if !reflect.DeepEqual(sent, c.updated) {
					t.Errorf("update body = %v\nwant %v", sent, c.updated)
				}
				if want := []string{"PATCH " + item, read}; !reflect.DeepEqual(calls, want) {
					t.Errorf("update calls = %v, want %v", calls, want)
				}
			} else if c.resource.UpdateContext != nil {
				t.Errorf("no update case for a resource that can update")
			}

			calls = nil
			if diags := c.resource.DeleteContext(ctx, d, meta); diags.HasError() {
				t.Fatalf("delete failed: %v", diags)
			}
			deleteAt := c.deleteAt
			if deleteAt == "" {
				deleteAt = item
			}
			if want := []string{"DELETE " + deleteAt}; !reflect.DeepEqual(calls, want) {
				t.Errorf("delete calls = %v, want %v", calls, want)
			}
		})
	}
}

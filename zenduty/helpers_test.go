package zenduty

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/Zenduty/zenduty-go-sdk/client"
	ctyjson "github.com/hashicorp/go-cty/cty/json"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// plannedData returns the data a create or update function receives during an
// apply: prior is the state left by the last read (nil for a create) and
// config the configuration being applied, so HasChange, GetChange and
// GetRawConfig behave as they do for real.
func plannedData(t *testing.T, r *schema.Resource, prior, config map[string]interface{}) *schema.ResourceData {
	t.Helper()
	var state *terraform.InstanceState
	if prior != nil {
		seed := r.Data(nil)
		seed.SetId(testUUID2)
		for k, v := range prior {
			if err := seed.Set(k, v); err != nil {
				t.Fatalf("set %s: %v", k, err)
			}
		}
		state = seed.State()
	}
	diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	// attributes the configuration leaves out are null in the raw value
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatalf("raw config: %v", err)
	}
	raw, err := ctyjson.Unmarshal(encoded, schema.InternalMap(r.Schema).CoreConfigSchema().ImpliedType())
	if err != nil {
		t.Fatalf("raw config: %v", err)
	}
	if diff == nil {
		diff = terraform.NewInstanceDiff()
	}
	diff.RawConfig = raw

	d, err := schema.InternalMap(r.Schema).Data(state, diff)
	if err != nil {
		t.Fatalf("data: %v", err)
	}
	return d
}

func TestIsValidUUID(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"1cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f", true},
		// any UUID version, not just v4
		{"1cd4b3f5-5f4c-1d1e-9c2a-0a1b2c3d4e5f", true},
		// the old validator's char class literally matched "|"
		{"1cd4b3f5-5f4c-4d1e-|c2a-0a1b2c3d4e5f", false},
		// a username is not a full UUID
		{"1cd4b3f5-5f4c-4d1e-9c2a-0", false},
		{"", false},
	}
	for _, c := range cases {
		if got := IsValidUUID(c.in); got != c.want {
			t.Errorf("IsValidUUID(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestIsValidUsername(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		// usernames are str(uuid4())[:25]
		{"1cd4b3f5-5f4c-4d1e-9c2a-0", true},
		{"1cd4b3f5-5f4c-1d1e-9c2a-0", true},
		// a full UUID is too long
		{"1cd4b3f5-5f4c-4d1e-9c2a-0a1b2c3d4e5f", false},
		{"1cd4b3f5-5f4c-4d1e-9c2a", false},
		{"", false},
	}
	for _, c := range cases {
		if got := IsValidUsername(c.in); got != c.want {
			t.Errorf("IsValidUsername(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestIsJSONString(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{`{"a":1}`, true},
		// arrays are valid JSON too; the old check rejected them
		{`[{"a":1}]`, true},
		{`"a"`, true},
		{`{`, false},
		{"", false},
	}
	for _, c := range cases {
		if got := isJSONString(c.in); got != c.want {
			t.Errorf("isJSONString(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// apiErr builds the typed error the SDK returns for a non-2xx response.
func apiErr(status int) error {
	return &client.Error{
		Code: status,
		ErrorResponse: &client.Response{
			Response: &http.Response{
				StatusCode: status,
				Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
				Request: &http.Request{
					Method: "GET",
					URL:    &url.URL{Scheme: "https", Host: "www.zenduty.com", Path: "/api/account/teams/"},
				},
			},
		},
	}
}

func TestIsRetryableError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"bad request", apiErr(400), false},
		{"unauthorized", apiErr(401), false},
		{"not found", apiErr(404), false},
		{"rate limited", apiErr(429), true},
		{"server error", apiErr(500), true},
		{"gateway timeout", apiErr(504), true},
		// transport failures never reached the API and are safe to retry
		{"transport", errors.New("dial tcp: i/o timeout"), true},
	}
	for _, c := range cases {
		if got := isRetryableError(c.err); got != c.want {
			t.Errorf("%s: isRetryableError() = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHandleReadError(t *testing.T) {
	testSchema := map[string]*schema.Schema{
		"name": {Type: schema.TypeString, Optional: true},
	}

	cases := []struct {
		name        string
		err         error
		wantErr     bool
		wantCleared bool
	}{
		{"404 clears state without error", apiErr(404), false, true},
		{"other API errors surface", apiErr(500), true, false},
		{"transport errors surface", errors.New("dial tcp: i/o timeout"), true, false},
		// the old string-matching wrapper would have dropped this live
		// resource from state
		{"404 mentioned in message only", errors.New("upstream said 404 Not Found"), true, false},
	}
	for _, c := range cases {
		d := schema.TestResourceDataRaw(t, testSchema, map[string]interface{}{})
		d.SetId("some-id")
		diags := handleReadError(d, c.err)
		if diags.HasError() != c.wantErr {
			t.Errorf("%s: HasError() = %v, want %v", c.name, diags.HasError(), c.wantErr)
		}
		if gotCleared := d.Id() == ""; gotCleared != c.wantCleared {
			t.Errorf("%s: id cleared = %v, want %v", c.name, gotCleared, c.wantCleared)
		}
	}
}

func TestPadTimeOfDay(t *testing.T) {
	cases := []struct{ in, want string }{
		{"9:5:3", "09:05:03"},
		{"09:05:03", "09:05:03"},
		{"23:59:59", "23:59:59"},
		{"not a time", "not a time"},
	}
	for _, c := range cases {
		if got := padTimeOfDay(c.in); got != c.want {
			t.Errorf("padTimeOfDay(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSuppressEquivalentJSONDiffs(t *testing.T) {
	cases := []struct {
		name     string
		old, new string
		want     bool
	}{
		{"formatting only", `{"a":1,"b":2}`, "{\n  \"a\": 1,\n  \"b\": 2\n}", true},
		{"key order only", `{"a":1,"b":2}`, `{"b":2,"a":1}`, true},
		{"different values", `{"a":1}`, `{"a":2}`, false},
		// unset is NOT the same as an empty object here: suppressing that
		// would stop rule_json from ever being written
		{"empty vs empty object", "", "{}", false},
		{"both unparseable and equal", "nope", "nope", true},
		{"both unparseable and different", "nope", "nah", false},
	}
	for _, c := range cases {
		if got := suppressEquivalentJSONDiffs("rule_json", c.old, c.new, nil); got != c.want {
			t.Errorf("%s: suppressEquivalentJSONDiffs(%q, %q) = %v, want %v", c.name, c.old, c.new, got, c.want)
		}
	}
}

func TestSuppressEquivalentJSONObjectDiffs(t *testing.T) {
	cases := []struct {
		name     string
		old, new string
		want     bool
	}{
		// the backend stores "{}" as the empty value, so these are the same
		{"empty vs empty object", "", "{}", true},
		{"empty object vs empty", "{}", "", true},
		{"formatting only", `{"a":1}`, "{\n  \"a\": 1\n}", true},
		{"empty vs non-empty", "", `{"a":1}`, false},
		{"different values", `{"a":1}`, `{"a":2}`, false},
	}
	for _, c := range cases {
		if got := suppressEquivalentJSONObjectDiffs("conditions", c.old, c.new, nil); got != c.want {
			t.Errorf("%s: suppressEquivalentJSONObjectDiffs(%q, %q) = %v, want %v", c.name, c.old, c.new, got, c.want)
		}
	}
}

func TestValidateNonZeroLength(t *testing.T) {
	cases := []struct {
		name    string
		in      interface{}
		wantErr bool
	}{
		{"regular value", "Scott", false},
		// the API permits whitespace-only values (e.g. user last names)
		{"whitespace only", " ", false},
		{"empty string", "", true},
		{"not a string", 7, true},
	}
	for _, c := range cases {
		diags := ValidateNonZeroLength()(c.in, nil)
		if gotErr := diags.HasError(); gotErr != c.wantErr {
			t.Errorf("%s: ValidateNonZeroLength()(%v) error = %v, want %v", c.name, c.in, gotErr, c.wantErr)
		}
	}
}

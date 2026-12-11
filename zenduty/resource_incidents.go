package zenduty

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"

	"github.com/Zenduty/zenduty-go-sdk/client"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// The API appends "\n\n[Created by: First Last(email)]" to the summary of
// every incident created through it, so the value read back never matches
// the configured one.
var createdBySuffix = regexp.MustCompile(`\n\n\[Created by: [^\]]*\]$`)

func resourceIncidents() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIncidentsCreate,
		UpdateContext: resourceIncidentUpdate,
		DeleteContext: resourceIncidentDelete,
		ReadContext:   resourceIncidentRead,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"service": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"escalation_policy": {
				Type: schema.TypeString,
				// optional in the API, which falls back to the service's policy
				Optional:    true,
				Computed:    true,
				Description: "unique_id of the escalation policy. Defaults to the escalation policy of the service.",
			},
			"user": {
				Type: schema.TypeString,
				// The API ignores this field and records the owner of the API
				// token as the creator, so it neither is required nor forces a
				// new incident.
				Optional:   true,
				Deprecated: "The API ignores user: an incident is created by the owner of the API token. Remove this argument.",
			},
			"title": {
				Type:     schema.TypeString,
				Required: true,
			},
			"summary": {
				Type:     schema.TypeString,
				Required: true,
				// ignore the server-appended "[Created by: ...]" suffix or
				// every plan after create shows a change
				DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
					return createdBySuffix.ReplaceAllString(old, "") == new
				},
			},
			"status": {
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(1, 3),
			},
			"urgency": {
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(0, 1),
				Description:  "Urgency of the incident: 0 (low) or 1 (high).",
			},
			// The attributes below are Computed as well as Optional: the API
			// fills them from the service, escalation and alert rules, and a
			// configuration that does not set one leaves its value alone.
			"assigned_to": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Username of the user the incident is assigned to. When unset, the assignee is left to escalation.",
			},
			"team_priority": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the team priority. Defaults to the priority of the service.",
			},
			"sla": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the SLA. Defaults to the SLA of the service.",
			},
			"incident_type_id": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the incident type. The API sets it only when the incident is created.",
			},
			"custom_fields": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: ValidateJSONObjectString(),
				DiffSuppressFunc: suppressJSONSubsetDiffs,
				Description:      "JSON object of custom field keys (field_key of zenduty_incident_custom_field) to values. On an existing incident the values are merged in: fields that are not named keep their value.",
			},
			"tags": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "unique_ids of the team tags on the incident. When unset, the incident's tags are left untouched; when set, the list is authoritative.",
			},
			"unique_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The unique_id of the incident (its id is the incident number).",
			},
		},
	}
}

func resourceIncidentsCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	newIncident := &client.Incident{}
	var diags diag.Diagnostics
	summary := d.Get("summary").(string)
	if summary != "" {
		newIncident.Summary = summary
	}
	if v, ok := d.GetOk("title"); ok {
		newIncident.Title = v.(string)
	}
	if v, ok := d.GetOk("user"); ok {
		newIncident.User = v.(string)
	}
	if v, ok := d.GetOk("escalation_policy"); ok {
		newIncident.EscalationPolicy = v.(string)
	}
	if v, ok := d.GetOk("service"); ok {
		newIncident.Service = v.(string)
	}
	// raw-config check because 0 (low) is a meaningful urgency, unlike the
	// zero value of most attributes; unset keeps the service default.
	newIncident.Urgency = configuredInt(d, "urgency")
	newIncident.AssignedTo = d.Get("assigned_to").(string)
	newIncident.TeamPriority = d.Get("team_priority").(string)
	newIncident.SLA = d.Get("sla").(string)
	newIncident.IncidentTypeID = d.Get("incident_type_id").(string)
	if v := d.Get("custom_fields").(string); v != "" {
		newIncident.CustomFields = json.RawMessage(v)
	}
	newIncident.Tags = expandStringSet(d.Get("tags"))

	incident, err := apiclient.Incidents.CreateIncident(newIncident)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(strconv.Itoa(incident.IncidentNumber))

	if v, ok := d.GetOk("status"); ok && v.(int) != incident.Status {
		newStatus := &client.IncidentStatus{Status: v.(int)}
		if _, err := apiclient.Incidents.UpdateIncident(d.Id(), newStatus); err != nil {
			return diag.FromErr(err)
		}
	}
	return append(diags, resourceIncidentRead(ctx, d, m)...)
}

// syncIncidentTags makes the incident's tags match want (team tag unique_ids).
func syncIncidentTags(apiclient *client.Client, incidentNumber string, want *schema.Set) error {
	attached, err := apiclient.Incidents.GetIncidentTags(incidentNumber)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, tag := range attached {
		have[tag.TeamTag] = true
		if !want.Contains(tag.TeamTag) {
			if err := apiclient.Incidents.DeleteIncidentTag(incidentNumber, tag.UniqueID); err != nil {
				return err
			}
		}
	}
	for _, tag := range want.List() {
		if !have[tag.(string)] {
			if _, err := apiclient.Incidents.CreateIncidentTags(incidentNumber, &client.AddIncidentTag{TagID: tag.(string)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func resourceIncidentUpdate(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	apiclient, _ := m.(*Config).Client()

	// only what changed is sent: an edit of the escalation policy or the
	// assignee notifies people, so an unchanged one must not be repeated
	patch := &client.IncidentStatus{}
	changed := false
	if d.HasChange("status") {
		patch.Status = d.Get("status").(int)
		changed = true
	}
	if d.HasChange("urgency") {
		urgency := d.Get("urgency").(int)
		patch.Urgency = &urgency
		changed = true
	}
	for key, field := range map[string]**string{
		"title":             &patch.Title,
		"summary":           &patch.Summary,
		"escalation_policy": &patch.EscalationPolicy,
		"sla":               &patch.SLA,
		"team_priority":     &patch.TeamPriority,
		"assigned_to":       &patch.AssignedTo,
	} {
		if value := d.Get(key).(string); d.HasChange(key) && value != "" {
			*field = &value
			changed = true
		}
	}
	if changed {
		if _, err := apiclient.Incidents.UpdateIncident(d.Id(), patch); err != nil {
			return diag.FromErr(err)
		}
	}
	if value := d.Get("custom_fields").(string); d.HasChange("custom_fields") && value != "" {
		if err := apiclient.Incidents.UpdateIncidentCustomFields(d.Id(), json.RawMessage(value)); err != nil {
			return diag.FromErr(err)
		}
	}
	if d.HasChange("tags") {
		if err := syncIncidentTags(apiclient, d.Id(), d.Get("tags").(*schema.Set)); err != nil {
			return diag.FromErr(err)
		}
	}
	return append(diags, resourceIncidentRead(Ctx, d, m)...)
}

// Incidents cannot be deleted via the Zenduty API; deleting the resource only
// removes it from Terraform state. The incident itself is left untouched.
func resourceIncidentDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {

	var diags diag.Diagnostics

	return diags
}

func resourceIncidentRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	var diags diag.Diagnostics
	incident, err := apiclient.Incidents.GetIncidentByNumber(d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("title", incident.Title)
	d.Set("summary", incident.Summary)
	d.Set("status", incident.Status)
	d.Set("urgency", incident.Urgency)
	d.Set("service", incident.Service)
	d.Set("escalation_policy", incident.EscalationPolicy)
	d.Set("unique_id", incident.UniqueID)
	d.Set("assigned_to", incident.AssignedTo)
	d.Set("team_priority", incident.TeamPriority)
	d.Set("sla", incident.SLA)
	d.Set("incident_type_id", incident.IncidentTypeID)
	if err := setJSONAttribute(d, "custom_fields", incident.CustomFields); err != nil {
		return diag.FromErr(err)
	}
	tags := make([]string, 0, len(incident.Tags))
	for _, tag := range incident.Tags {
		tags = append(tags, tag.TeamTag)
	}
	d.Set("tags", tags)

	return diags
}

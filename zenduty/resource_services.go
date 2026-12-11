package zenduty

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Zenduty/zenduty-go-sdk/client"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// Service collation modes; 2 is unused.
const (
	collationOff          = 0
	collationTimeBased    = 1
	collationContentBased = 3
)

// Service acknowledgement timeout rule modes.
const (
	ackRuleModeUrgency  = "urgency"
	ackRuleModePriority = "priority"
)

// validateServiceAckTimeoutRules applies the API's rules at plan time: every
// rule uses the same mode, a priority rule names a priority, and no urgency
// or priority has two rules.
func validateServiceAckTimeoutRules(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	if !diff.NewValueKnown("acknowledgement_timeout_rules") {
		return nil
	}
	rules := diff.Get("acknowledgement_timeout_rules").([]interface{})
	seen := map[string]bool{}
	for i, rule := range rules {
		ruleMap, ok := rule.(map[string]interface{})
		if !ok {
			continue
		}
		// values that are not known yet read as empty; leave those to the API
		for _, field := range []string{"mode", "urgency", "team_priority"} {
			if !diff.NewValueKnown(fmt.Sprintf("acknowledgement_timeout_rules.%d.%s", i, field)) {
				return nil
			}
		}
		mode, _ := ruleMap["mode"].(string)
		priority, _ := ruleMap["team_priority"].(string)
		if first, _ := rules[0].(map[string]interface{}); first != nil && mode != first["mode"] {
			return fmt.Errorf("acknowledgement_timeout_rules[%d]: all rules must use the same mode, got %q and %q", i, first["mode"], mode)
		}
		bucket := fmt.Sprintf("urgency %v", ruleMap["urgency"])
		if mode == ackRuleModePriority {
			if priority == "" {
				return fmt.Errorf("acknowledgement_timeout_rules[%d]: team_priority is required when mode is %q", i, ackRuleModePriority)
			}
			bucket = "team_priority " + priority
		} else if priority != "" {
			return fmt.Errorf("acknowledgement_timeout_rules[%d]: team_priority cannot be set when mode is %q", i, ackRuleModeUrgency)
		}
		if seen[bucket] {
			return fmt.Errorf("acknowledgement_timeout_rules[%d]: %s already has a rule", i, bucket)
		}
		seen[bucket] = true
	}
	return nil
}

func resourceServices() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreateServices,
		UpdateContext: resourceUpdateServices,
		DeleteContext: resourceDeleteServices,
		ReadContext:   resourceReadServices,
		CustomizeDiff: validateServiceAckTimeoutRules,
		Importer: &schema.ResourceImporter{
			State: resourceServiceImporter,
		},

		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"escalation_policy": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"team_id": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the team the service belongs to. Changing it moves the service to that team; escalation_policy, sla, team_priority and task_template must then name objects of the new team.",
			},
			"description": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"summary": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"collation": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntInSlice([]int{collationOff, collationTimeBased, collationContentBased}),
			},
			"collation_time": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntBetween(0, 1440),
			},
			"sla": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"task_template": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"team_priority": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"auto_resolve_timeout": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntAtLeast(0),
				Description:  "Seconds after which open incidents auto-resolve. 0 disables auto-resolution.",
			},
			"acknowledgement_timeout": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntAtLeast(-1),
				Description:  "Seconds after which unacknowledged incidents re-trigger. 0 disables the timeout and -1 never re-triggers (the default to combine with acknowledgement_timeout_rules); the backend requires at least 600 seconds otherwise.",
			},
			"acknowledgement_timeout_rules": {
				Type:     schema.TypeList,
				Optional: true,
				// Computed so that a configuration without these blocks keeps
				// the rules the service has (for example ones set in the
				// dashboard) instead of planning their removal.
				Computed:    true,
				Description: "Acknowledgement timeouts for incidents of one urgency or one team priority, replacing acknowledgement_timeout for them. All rules use the same mode. With no block, the rules the service has are left untouched; with one or more, the list is authoritative.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"mode": {
							Type:         schema.TypeString,
							Required:     true,
							ValidateFunc: validation.StringInSlice([]string{ackRuleModeUrgency, ackRuleModePriority}, false),
							Description:  "What the rule matches on: urgency or priority.",
						},
						"urgency": {
							Type:         schema.TypeInt,
							Optional:     true,
							ValidateFunc: validation.IntBetween(0, 1),
							Description:  "For mode urgency, the urgency the rule applies to: 0 (low, the default) or 1 (high).",
						},
						"team_priority": {
							Type:             schema.TypeString,
							Optional:         true,
							ValidateDiagFunc: ValidateUUID(),
							Description:      "For mode priority, the unique_id of the team priority the rule applies to.",
						},
						"timeout": {
							Type:         schema.TypeInt,
							Required:     true,
							ValidateFunc: validation.IntAtLeast(-1),
							Description:  "Seconds after which unacknowledged incidents re-trigger, or -1 to never re-trigger.",
						},
					},
				},
			},
			"status": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			"under_maintenance": {
				Type:     schema.TypeBool,
				Computed: true,
			},
			"creation_date": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func CreateServices(Ctx context.Context, d *schema.ResourceData, m interface{}) (*client.Services, error) {
	newService := &client.Services{}

	if v, ok := d.GetOk("name"); ok {
		newService.Name = v.(string)
	}
	if v, ok := d.GetOk("escalation_policy"); ok {
		newService.EscalationPolicy = v.(string)
	}
	if v, ok := d.GetOk("description"); ok {
		newService.Description = v.(string)
	}
	if v, ok := d.GetOk("summary"); ok {
		newService.Summary = v.(string)
	}
	if v, ok := d.GetOk("collation"); ok {
		newService.Collation = v.(int)
	}
	if v, ok := d.GetOk("collation_time"); ok {

		newService.CollationTime = v.(int)

	}
	if v, ok := d.GetOk("sla"); ok {
		newService.SLA = v.(string)
	}
	if v, ok := d.GetOk("task_template"); ok {
		newService.TaskTemplate = v.(string)
	}
	if v, ok := d.GetOk("team_priority"); ok {
		newService.TeamPriority = v.(string)
	}
	newService.AutoResolveTimeout = d.Get("auto_resolve_timeout").(int)
	newService.AcknowledgmentTimeout = d.Get("acknowledgement_timeout").(int)
	// -1 (never re-trigger) is a timeout in effect, 0 is none
	newService.AcknowledgementTimeoutEnabled = newService.AcknowledgmentTimeout != 0
	if blocksConfigured(d, "acknowledgement_timeout_rules") {
		rules := expandServiceAckTimeoutRules(d.Get("acknowledgement_timeout_rules").([]interface{}))
		newService.AcknowledgementTimeoutRules = &rules
	}
	if newService.Collation != 0 && newService.CollationTime == 0 {
		return nil, fmt.Errorf("collation_time is required when collation is enabled")
	}
	if newService.Collation == 0 && newService.CollationTime != 0 {
		return nil, fmt.Errorf("collation_time cannot be set without enabling collation")
	}
	return newService, nil
}

func resourceCreateServices(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}

	newService, serviceErr := CreateServices(Ctx, d, m)
	if serviceErr != nil {
		return diag.FromErr(serviceErr)
	}

	var diags diag.Diagnostics
	service, err := apiclient.Services.CreateService(teamID, newService)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(service.UniqueID)
	d.Set("team_id", teamID)

	return diags
}

func resourceUpdateServices(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}
	newService, serviceErr := CreateServices(Ctx, d, m)
	if serviceErr != nil {
		return diag.FromErr(serviceErr)

	}

	if d.HasChange("team_id") {
		// The move needs the new team's escalation policy (and takes its SLA,
		// priority and task template) in the same request; the update below
		// then applies the rest under the new team.
		oldTeam, _ := d.GetChange("team_id")
		moveErr := apiclient.Services.MoveService(oldTeam.(string), id, &client.ServiceMove{
			TargetTeam:       teamID,
			EscalationPolicy: newService.EscalationPolicy,
			SLA:              newService.SLA,
			TeamPriority:     newService.TeamPriority,
			TaskTemplate:     newService.TaskTemplate,
		})
		if moveErr != nil {
			return diag.FromErr(moveErr)
		}
	}

	_, err := apiclient.Services.UpdateService(teamID, id, newService)
	if err != nil {
		return diag.FromErr(err)
	}
	return readServices(Ctx, d, m, false)
}

func resourceDeleteServices(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}
	var diags diag.Diagnostics
	err := apiclient.Services.DeleteService(teamID, id)
	if err != nil {
		return diag.FromErr(err)
	}
	return diags
}

func resourceReadServices(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return readServices(Ctx, d, m, true)
}

// checkPolicy warns on collation 3 without an active policy; off after an
// update, when a policy in the same config is not created yet.
func readServices(Ctx context.Context, d *schema.ResourceData, m interface{}, checkPolicy bool) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if emptyString(teamID) {
		return diag.FromErr(errors.New("team_id is required"))
	}
	var diags diag.Diagnostics
	service, err := apiclient.Services.GetServicesByID(teamID, id)
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("name", service.Name)
	d.Set("escalation_policy", service.EscalationPolicy)
	d.Set("description", service.Description)
	d.Set("summary", service.Summary)
	d.Set("collation", service.Collation)
	d.Set("collation_time", service.CollationTime)
	d.Set("sla", service.SLA)
	d.Set("task_template", service.TaskTemplate)
	d.Set("team_priority", service.TeamPriority)
	d.Set("team_id", teamID)
	d.Set("auto_resolve_timeout", service.AutoResolveTimeout)
	// a stored timeout only counts while the enabled flag is on; report the
	// effective value so 0 always means "disabled"
	if service.AcknowledgementTimeoutEnabled {
		d.Set("acknowledgement_timeout", service.AcknowledgmentTimeout)
	} else {
		d.Set("acknowledgement_timeout", 0)
	}
	if service.AcknowledgementTimeoutRules != nil {
		if err := d.Set("acknowledgement_timeout_rules", flattenServiceAckTimeoutRules(*service.AcknowledgementTimeoutRules)); err != nil {
			return diag.FromErr(err)
		}
	}
	d.Set("status", service.Status)
	d.Set("under_maintenance", service.UnderMaintenance)
	d.Set("creation_date", service.CreationDate)

	if checkPolicy && service.Collation == collationContentBased {
		diags = append(diags, warnIfNoActiveGroupingPolicy(apiclient, teamID, id)...)
	}
	return diags
}

func expandServiceAckTimeoutRules(rules []interface{}) []client.ServiceAckTimeoutRule {
	expanded := make([]client.ServiceAckTimeoutRule, len(rules))
	for i, rule := range rules {
		ruleMap := rule.(map[string]interface{})
		expanded[i] = client.ServiceAckTimeoutRule{Mode: ruleMap["mode"].(string), Timeout: ruleMap["timeout"].(int)}
		if expanded[i].Mode == ackRuleModePriority {
			priority := ruleMap["team_priority"].(string)
			expanded[i].TeamPriority = &priority
		} else {
			urgency := ruleMap["urgency"].(int)
			expanded[i].Urgency = &urgency
		}
	}
	return expanded
}

func flattenServiceAckTimeoutRules(rules []client.ServiceAckTimeoutRule) []map[string]interface{} {
	flattened := make([]map[string]interface{}, len(rules))
	for i, rule := range rules {
		flattened[i] = map[string]interface{}{"mode": rule.Mode, "timeout": rule.Timeout, "urgency": 0, "team_priority": ""}
		if rule.Urgency != nil {
			flattened[i]["urgency"] = *rule.Urgency
		}
		if rule.TeamPriority != nil {
			flattened[i]["team_priority"] = *rule.TeamPriority
		}
	}
	return flattened
}

func resourceServiceImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 2 {
		return nil, fmt.Errorf("unexpected format of id (%q), expected <team_id>/<service_id>", d.Id())
	} else if !IsValidUUID(parts[0]) {
		return nil, fmt.Errorf("invalid team_id (%q)", parts[0])
	} else if !IsValidUUID(parts[1]) {
		return nil, fmt.Errorf("invalid service_id (%q)", parts[1])
	}
	d.Set("team_id", parts[0])
	d.SetId(parts[1])
	return []*schema.ResourceData{d}, nil
}

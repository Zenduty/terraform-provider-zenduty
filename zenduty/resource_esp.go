package zenduty

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Zenduty/zenduty-go-sdk/client"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceEsp() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreateEsp,
		UpdateContext: resourceUpdateEsp,
		DeleteContext: resourceDeleteEsp,
		ReadContext:   resourceReadEsp,
		CustomizeDiff: validateEspDiff,
		Importer: &schema.ResourceImporter{
			State: resourceEscalationPolicyImporter,
		},

		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"summary": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"description": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"team_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"rules": &schema.Schema{
				Type:     schema.TypeList,
				Optional: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"delay": {
							Type:     schema.TypeInt,
							Optional: true,
						},
						"position": {
							Type:     schema.TypeInt,
							Computed: true,
						},
						"unique_id": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"targets": {
							Type:     schema.TypeList,
							Optional: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"target_type": {
										Type:         schema.TypeInt,
										Optional:     true,
										ValidateFunc: validation.IntInSlice([]int{1, 2}),
										Description:  "Type of the target: 1 (schedule) or 2 (user).",
									},
									"target_id": {
										Type:     schema.TypeString,
										Optional: true,
									},
									"position": {
										Type:     schema.TypeInt,
										Computed: true,
									},
								},
							},
						},
					},
				},
			},
			"repeat_policy": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntBetween(0, 10),
			},
			"move_to_next": {
				Type:     schema.TypeBool,
				Optional: true,
				// the API and the dashboard default to true
				Default:     true,
				Description: "Move to the next rule when the current rule has nobody to notify. Defaults to true.",
			},
			"global_ep": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				ForceNew:    true,
				Description: "Create as a global (account-level) escalation policy instead of a team-level one.",
			},
			"assignee_strategy": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      client.AssigneeStrategyAny,
				ValidateFunc: validation.IntInSlice([]int{client.AssigneeStrategyAny, client.AssigneeStrategyRoundRobin}),
				Description:  "Incident assignment: 1 notifies every target (default), 2 assigns via round-robin.",
			},
			"notify_round_robin_assignee_only": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Notify only the round-robin assignee. Requires assignee_strategy = 2.",
			},
		},
	}
}

// validateEspAssignmentSettings rejects unknown strategies and notify-only without round-robin.
func validateEspAssignmentSettings(strategy int, notifyRRAssigneeOnly bool) error {
	if strategy != client.AssigneeStrategyAny && strategy != client.AssigneeStrategyRoundRobin {
		return fmt.Errorf("assignee_strategy must be %d (any) or %d (round-robin), got %d",
			client.AssigneeStrategyAny, client.AssigneeStrategyRoundRobin, strategy)
	}
	if notifyRRAssigneeOnly && strategy != client.AssigneeStrategyRoundRobin {
		return fmt.Errorf("notify_round_robin_assignee_only can only be true when assignee_strategy is %d (round-robin)",
			client.AssigneeStrategyRoundRobin)
	}
	return nil
}

// validateEspRuleDelays applies the API's rule: the first rule has delay 0 and
// each later rule a strictly greater delay than the one before it.
func validateEspRuleDelays(rules []interface{}) error {
	previous := -1
	for i, rule := range rules {
		ruleMap, ok := rule.(map[string]interface{})
		if !ok {
			continue
		}
		delay, _ := ruleMap["delay"].(int)
		if i == 0 && delay != 0 {
			return fmt.Errorf("rules[0]: delay must be 0 for the first rule, got %d", delay)
		}
		if delay <= previous {
			return fmt.Errorf("rules[%d]: delay %d must be greater than the previous rule's delay %d", i, delay, previous)
		}
		previous = delay
	}
	return nil
}

func validateEspDiff(ctx context.Context, diff *schema.ResourceDiff, m interface{}) error {
	// Values that are not known yet read as zero here and would report a
	// bogus error; those cases are left to the apply-time checks.
	if diff.NewValueKnown("rules") {
		rules := diff.Get("rules").([]interface{})
		known := true
		for i := range rules {
			known = known && diff.NewValueKnown(fmt.Sprintf("rules.%d.delay", i))
		}
		if known {
			if err := validateEspRuleDelays(rules); err != nil {
				return err
			}
		}
	}
	if !diff.NewValueKnown("assignee_strategy") || !diff.NewValueKnown("notify_round_robin_assignee_only") {
		return nil
	}
	return validateEspAssignmentSettings(diff.Get("assignee_strategy").(int), diff.Get("notify_round_robin_assignee_only").(bool))
}

// expandEspAssignmentSettings builds assignment_settings; it is always included in the payload.
func expandEspAssignmentSettings(d *schema.ResourceData) (*client.EscalationPolicyAssignmentSettings, error) {
	settings := &client.EscalationPolicyAssignmentSettings{
		AssigneeStrategy: d.Get("assignee_strategy").(int),
		CallRRAssignee:   d.Get("notify_round_robin_assignee_only").(bool),
	}
	if settings.AssigneeStrategy == 0 {
		settings.AssigneeStrategy = client.AssigneeStrategyAny
	}
	if err := validateEspAssignmentSettings(settings.AssigneeStrategy, settings.CallRRAssignee); err != nil {
		return nil, err
	}
	return settings, nil
}

// flattenEspAssignmentSettings defaults to (any, false) when settings are missing.
func flattenEspAssignmentSettings(settings *client.EscalationPolicyAssignmentSettings) (int, bool) {
	if settings == nil || settings.AssigneeStrategy == 0 {
		return client.AssigneeStrategyAny, false
	}
	return settings.AssigneeStrategy, settings.CallRRAssignee
}

func CreateEsp(Ctx context.Context, d *schema.ResourceData, m interface{}) (*client.EscalationPolicy, diag.Diagnostics) {
	newEsp := &client.EscalationPolicy{}
	rules := d.Get("rules").([]interface{})
	if v, ok := d.GetOk("name"); ok {
		newEsp.Name = v.(string)
	}
	if v, ok := d.GetOk("summary"); ok {
		newEsp.Summary = v.(string)
	}
	if v, ok := d.GetOk("description"); ok {
		newEsp.Description = v.(string)
	}
	if v, ok := d.GetOk("team_id"); ok {
		newEsp.Team = v.(string)
	}
	if v, ok := d.GetOk("repeat_policy"); ok {
		newEsp.RepeatPolicy = v.(int)
	}
	newEsp.MoveToNext = d.Get("move_to_next").(bool)
	newEsp.GlobalEp = d.Get("global_ep").(bool)
	assignmentSettings, err := expandEspAssignmentSettings(d)
	if err != nil {
		return nil, diag.FromErr(err)
	}
	newEsp.AssignmentSettings = assignmentSettings
	if err := validateEspRuleDelays(rules); err != nil {
		return nil, diag.FromErr(err)
	}
	newEsp.Rules = make([]client.Rules, len(rules))
	for i, rule := range rules {

		ruleMap := rule.(map[string]interface{})
		newRule := client.Rules{}
		if v, ok := ruleMap["delay"]; ok {
			newRule.Delay = v.(int)
		}
		// Check if position was explicitly set by user
		if v, exists := ruleMap["position"]; exists && v != nil {
			// Only use user-specified position if it's not 0 (which might be default)
			if v.(int) != 0 {
				newRule.Position = v.(int)
			} else {
				// Position is 0, which might be default, so auto-assign
				newRule.Position = i + 1
			}
		} else {
			// No position specified, auto-assign (starting from 1)
			newRule.Position = i + 1
		}

		if v, ok := ruleMap["targets"]; ok {
			targets := v.([]interface{})
			newRule.Targets = make([]client.Targets, len(targets))
			for j, target := range targets {
				targetMap := target.(map[string]interface{})
				newTarget := client.Targets{}
				if v, ok := targetMap["target_type"]; ok {
					newTarget.TargetType = v.(int)
				}
				if v, ok := targetMap["target_id"]; ok {
					newTarget.TargetID = v.(string)
				}
				// Check if target position was explicitly set by user
				if v, exists := targetMap["position"]; exists && v != nil {
					// Only use user-specified position if it's not 0 (which might be default)
					if v.(int) != 0 {
						newTarget.Position = v.(int)
					} else {
						// Position is 0, which might be default, so auto-assign
						newTarget.Position = j
					}
				} else {
					// No position specified, auto-assign
					newTarget.Position = j
				}

				newRule.Targets[j] = newTarget
			}
		}

		newEsp.Rules[i] = newRule
	}

	return newEsp, nil

}

func flattenRules(rules []client.Rules) []map[string]interface{} {
	sort.SliceStable(rules, func(i, j int) bool {
		return rules[i].Position < rules[j].Position
	})

	result := make([]map[string]interface{}, len(rules))
	for i, rule := range rules {
		result[i] = map[string]interface{}{
			"delay":     rule.Delay,
			"position":  rule.Position,
			"unique_id": rule.UniqueID,
			"targets":   flattenTargets(rule.Targets),
		}
	}
	return result
}

func flattenTargets(targets []client.Targets) []map[string]interface{} {
	sort.SliceStable(targets, func(i, j int) bool {
		return targets[i].Position < targets[j].Position
	})

	result := make([]map[string]interface{}, len(targets))
	for i, target := range targets {
		result[i] = map[string]interface{}{
			"target_type": target.TargetType,
			"target_id":   target.TargetID,
			"position":    target.Position,
		}
	}
	return result
}

func resourceCreateEsp(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	var diags diag.Diagnostics
	newEsp, createErr := CreateEsp(Ctx, d, m)
	if createErr != nil {
		return createErr
	}

	esp, err := apiclient.Esp.CreateEscalationPolicy(newEsp.Team, newEsp)

	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(esp.UniqueID)

	readErr := resourceReadEsp(Ctx, d, m)
	if readErr != nil {
		return readErr
	}

	return diags

}

func resourceUpdateEsp(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	newEsp, createErr := CreateEsp(Ctx, d, m)
	if createErr != nil {
		return createErr
	}
	id := d.Id()
	var diags diag.Diagnostics

	_, err := apiclient.Esp.UpdateEscalationPolicy(newEsp.Team, id, newEsp)

	if err != nil {
		return diag.FromErr(err)
	}
	return diags
}

func resourceDeleteEsp(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}
	var diags diag.Diagnostics
	err := apiclient.Esp.DeleteEscalationPolicy(teamID, id)
	if err != nil {
		return diag.FromErr(err)
	}
	return diags
}
func resourceReadEsp(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	if v, ok := d.GetOk("team_id"); ok {
		teamID = v.(string)
	}

	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required "))
	}
	var diags diag.Diagnostics
	esp, err := apiclient.Esp.GetEscalationPolicyByID(teamID, id)
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("name", esp.Name)
	d.Set("team_id", esp.Team)
	d.Set("summary", esp.Summary)
	d.Set("description", esp.Description)
	d.Set("repeat_policy", esp.RepeatPolicy)
	d.Set("move_to_next", esp.MoveToNext)
	d.Set("global_ep", esp.GlobalEp)
	strategy, notifyRRAssigneeOnly := flattenEspAssignmentSettings(esp.AssignmentSettings)
	d.Set("assignee_strategy", strategy)
	d.Set("notify_round_robin_assignee_only", notifyRRAssigneeOnly)
	if err := d.Set("rules", flattenRules(esp.Rules)); err != nil {
		return diag.FromErr(err)
	}

	return diags
}

func resourceEscalationPolicyImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 2 {
		return nil, fmt.Errorf("unexpected format of id (%q), expected <team_id>/<esp_id>", d.Id())
	} else if !IsValidUUID(parts[0]) {
		return nil, fmt.Errorf("invalid team_id (%q)", parts[0])
	} else if !IsValidUUID(parts[1]) {
		return nil, fmt.Errorf("invalid escalationpolicyid (%q)", parts[1])
	}
	d.Set("team_id", parts[0])
	d.SetId(parts[1])
	return []*schema.ResourceData{d}, nil
}

package zenduty

import (
	"context"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceNotificationRuleTemplate() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreateNotificationRuleTemplate,
		ReadContext:   resourceReadNotificationRuleTemplate,
		UpdateContext: resourceUpdateNotificationRuleTemplate,
		DeleteContext: resourceDeleteNotificationRuleTemplate,
		Importer: &schema.ResourceImporter{
			State: resourceNotificationRuleTemplateImporter,
		},
		Description: "One step of the account's default notification rules: the rules a new user starts with. The combination of urgency, contact_type and start_delay is unique in the account.",
		Schema: map[string]*schema.Schema{
			"urgency": {
				Type:         schema.TypeInt,
				Required:     true,
				ValidateFunc: validation.IntBetween(0, 1),
				Description:  "Urgency of the incidents the step applies to: 0 (low) or 1 (high).",
			},
			"contact_type": {
				Type:         schema.TypeInt,
				Required:     true,
				ValidateFunc: validation.IntBetween(1, 7),
				Description:  "How the user is notified: 1 email, 2 sms, 3 phone, 4 slack, 5 msteams, 6 push, 7 gchat.",
			},
			"start_delay": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      0,
				ValidateFunc: validation.IntAtLeast(0),
				Description:  "Minutes after the incident is assigned before this notification is sent. Defaults to 0.",
			},
		},
	}
}

// expandNotificationRuleTemplate always carries all three values: the API
// needs start_delay on every write, partial updates included.
func expandNotificationRuleTemplate(d *schema.ResourceData) *client.NotificationRuleTemplate {
	return &client.NotificationRuleTemplate{
		Urgency:     d.Get("urgency").(int),
		ContactType: d.Get("contact_type").(int),
		StartDelay:  d.Get("start_delay").(int),
	}
}

func resourceCreateNotificationRuleTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.NotificationRuleTemplate.CreateNotificationRuleTemplate(expandNotificationRuleTemplate(d))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadNotificationRuleTemplate(ctx, d, m)
}

func resourceUpdateNotificationRuleTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if _, err := apiclient.NotificationRuleTemplate.UpdateNotificationRuleTemplate(d.Id(), expandNotificationRuleTemplate(d)); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadNotificationRuleTemplate(ctx, d, m)
}

func resourceReadNotificationRuleTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	template, err := apiclient.NotificationRuleTemplate.GetNotificationRuleTemplate(d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("urgency", template.Urgency)
	d.Set("contact_type", template.ContactType)
	d.Set("start_delay", template.StartDelay)
	return nil
}

func resourceDeleteNotificationRuleTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.NotificationRuleTemplate.DeleteNotificationRuleTemplate(d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceNotificationRuleTemplateImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByUUID(d, "notification_rule_template_id")
}

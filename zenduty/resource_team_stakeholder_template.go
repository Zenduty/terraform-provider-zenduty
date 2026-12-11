package zenduty

import (
	"context"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceTeamStakeholderTemplate() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreateTeamStakeholderTemplate,
		ReadContext:   resourceReadTeamStakeholderTemplate,
		UpdateContext: resourceUpdateTeamStakeholderTemplate,
		DeleteContext: resourceDeleteTeamStakeholderTemplate,
		Importer: &schema.ResourceImporter{
			State: resourceTeamStakeholderTemplateImporter,
		},
		Description: "A stakeholder update template of one team. Use zenduty_account_stakeholder_template for a template every team can use.",
		Schema: map[string]*schema.Schema{
			"team_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"title": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateNonZeroLength(),
				Description:      "Title of the template.",
			},
			"subject": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Subject line of the stakeholder update.",
			},
			"template": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Body of the stakeholder update.",
			},
		},
	}
}

func expandTeamStakeholderTemplate(d *schema.ResourceData) *client.TeamStakeholderTemplate {
	return &client.TeamStakeholderTemplate{
		Title:    d.Get("title").(string),
		Subject:  d.Get("subject").(string),
		Template: d.Get("template").(string),
	}
}

func resourceCreateTeamStakeholderTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.TeamStakeholderTemplate.CreateTeamStakeholderTemplate(d.Get("team_id").(string), expandTeamStakeholderTemplate(d))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadTeamStakeholderTemplate(ctx, d, m)
}

func resourceUpdateTeamStakeholderTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if _, err := apiclient.TeamStakeholderTemplate.UpdateTeamStakeholderTemplate(d.Get("team_id").(string), d.Id(), expandTeamStakeholderTemplate(d)); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadTeamStakeholderTemplate(ctx, d, m)
}

func resourceReadTeamStakeholderTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	template, err := apiclient.TeamStakeholderTemplate.GetTeamStakeholderTemplate(d.Get("team_id").(string), d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("title", template.Title)
	d.Set("subject", template.Subject)
	d.Set("template", template.Template)
	return nil
}

func resourceDeleteTeamStakeholderTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.TeamStakeholderTemplate.DeleteTeamStakeholderTemplate(d.Get("team_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceTeamStakeholderTemplateImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByTeamAndUUID(d, "stakeholder_template_id")
}

package zenduty

import (
	"context"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourcePostmortemTemplate() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreatePostmortemTemplate,
		ReadContext:   resourceReadPostmortemTemplate,
		UpdateContext: resourceUpdatePostmortemTemplate,
		DeleteContext: resourceDeletePostmortemTemplate,
		Importer: &schema.ResourceImporter{
			State: resourcePostmortemTemplateImporter,
		},
		Description: "A postmortem template of one team.",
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
			"template": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Body of the template.",
			},
			"is_active": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Whether the template is active. Defaults to false, as in the API.",
			},
		},
	}
}

func expandPostmortemTemplate(d *schema.ResourceData) *client.PostmortemTemplate {
	return &client.PostmortemTemplate{
		Title:    d.Get("title").(string),
		Template: d.Get("template").(string),
		IsActive: d.Get("is_active").(bool),
	}
}

func resourceCreatePostmortemTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.Postmortem.CreatePostmortemTemplate(d.Get("team_id").(string), expandPostmortemTemplate(d))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadPostmortemTemplate(ctx, d, m)
}

func resourceUpdatePostmortemTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if _, err := apiclient.Postmortem.UpdatePostmortemTemplate(d.Get("team_id").(string), d.Id(), expandPostmortemTemplate(d)); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadPostmortemTemplate(ctx, d, m)
}

func resourceReadPostmortemTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	template, err := apiclient.Postmortem.GetPostmortemTemplate(d.Get("team_id").(string), d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("title", template.Title)
	d.Set("template", template.Template)
	d.Set("is_active", template.IsActive)
	return nil
}

func resourceDeletePostmortemTemplate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.Postmortem.DeletePostmortemTemplate(d.Get("team_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourcePostmortemTemplateImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByTeamAndUUID(d, "postmortem_template_id")
}

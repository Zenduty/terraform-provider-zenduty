package zenduty

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourcePostmortemRequiredField() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreatePostmortemRequiredField,
		ReadContext:   resourceReadPostmortemRequiredField,
		DeleteContext: resourceDeletePostmortemRequiredField,
		Importer: &schema.ResourceImporter{
			State: resourcePostmortemRequiredFieldImporter,
		},
		Description: "Makes a team require a custom postmortem field. Both attributes force a new resource; the API has no update.",
		Schema: map[string]*schema.Schema{
			"team_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"field": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the zenduty_postmortem_field the team requires.",
			},
		},
	}
}

func resourceCreatePostmortemRequiredField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.Postmortem.CreateTeamRequiredPostmortemField(d.Get("team_id").(string), d.Get("field").(string))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadPostmortemRequiredField(ctx, d, m)
}

func resourceReadPostmortemRequiredField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	required, err := apiclient.Postmortem.GetTeamRequiredPostmortemField(d.Get("team_id").(string), d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("field", required.Field)
	return nil
}

// The API deletes a requirement by the unique_id of the field, not by its own.
func resourceDeletePostmortemRequiredField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.Postmortem.DeleteTeamRequiredPostmortemField(d.Get("team_id").(string), d.Get("field").(string)); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourcePostmortemRequiredFieldImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByTeamAndUUID(d, "required_field_id")
}

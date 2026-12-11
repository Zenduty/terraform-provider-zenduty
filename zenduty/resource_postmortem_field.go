package zenduty

import (
	"context"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourcePostmortemField() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreatePostmortemField,
		ReadContext:   resourceReadPostmortemField,
		UpdateContext: resourceUpdatePostmortemField,
		DeleteContext: resourceDeletePostmortemField,
		Importer: &schema.ResourceImporter{
			State: resourcePostmortemFieldImporter,
		},
		Description: "A custom postmortem field of the account. Use zenduty_postmortem_required_field to make a team require it.",
		Schema: map[string]*schema.Schema{
			"field_name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateNonZeroLength(),
				Description:      "Name of the field.",
			},
			"field_type": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      client.PostmortemFieldString,
				ValidateFunc: validation.IntBetween(client.PostmortemFieldString, client.PostmortemFieldDate),
				Description:  "Type of the field: 0 string (default), 1 boolean, 2 integer, 3 date.",
			},
			"max_characters": {
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      256,
				ValidateFunc: validation.IntAtLeast(1),
				Description:  "Longest value the field takes. Defaults to 256.",
			},
		},
	}
}

func expandPostmortemField(d *schema.ResourceData) *client.PostmortemField {
	return &client.PostmortemField{
		FieldName:     d.Get("field_name").(string),
		FieldType:     d.Get("field_type").(int),
		MaxCharacters: d.Get("max_characters").(int),
	}
}

func resourceCreatePostmortemField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.Postmortem.CreatePostmortemField(expandPostmortemField(d))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadPostmortemField(ctx, d, m)
}

func resourceUpdatePostmortemField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if _, err := apiclient.Postmortem.UpdatePostmortemField(d.Id(), expandPostmortemField(d)); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadPostmortemField(ctx, d, m)
}

func resourceReadPostmortemField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	field, err := apiclient.Postmortem.GetPostmortemField(d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("field_name", field.FieldName)
	d.Set("field_type", field.FieldType)
	d.Set("max_characters", field.MaxCharacters)
	return nil
}

func resourceDeletePostmortemField(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.Postmortem.DeletePostmortemField(d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourcePostmortemFieldImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByUUID(d, "postmortem_field_id")
}

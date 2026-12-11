package zenduty

import (
	"context"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// restrictedEmailDomainFlags are the kinds of email a domain can be allowed for.
var restrictedEmailDomainFlags = map[string]string{
	"stakeholder_comms_restricted": "Allow the domain for stakeholder updates.",
	"outgoing_comms_restricted":    "Allow the domain for outgoing email integrations.",
	"user_profile_restricted":      "Allow the domain for the email addresses of user profiles.",
	"user_invite_restricted":       "Allow the domain for user invitations.",
}

func resourceRestrictedEmailDomain() *schema.Resource {
	r := &schema.Resource{
		CreateContext: resourceCreateRestrictedEmailDomain,
		ReadContext:   resourceReadRestrictedEmailDomain,
		UpdateContext: resourceUpdateRestrictedEmailDomain,
		DeleteContext: resourceDeleteRestrictedEmailDomain,
		Importer: &schema.ResourceImporter{
			State: resourceRestrictedEmailDomainImporter,
		},
		Description: "An email domain the account allows. Each flag is a kind of email: once an enabled domain sets a flag, addresses of that kind must be on one of the enabled domains that set it.",
		Schema: map[string]*schema.Schema{
			"domain": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateNonZeroLength(),
				Description:      "The email domain, e.g. example.com. Unique in the account.",
			},
			"is_enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Whether the domain is in effect. Defaults to false, as in the API.",
			},
		},
	}
	for flag, description := range restrictedEmailDomainFlags {
		r.Schema[flag] = &schema.Schema{Type: schema.TypeBool, Optional: true, Default: false, Description: description}
	}
	return r
}

func expandRestrictedEmailDomain(d *schema.ResourceData) *client.RestrictedEmailDomain {
	return &client.RestrictedEmailDomain{
		Domain:                     d.Get("domain").(string),
		IsEnabled:                  d.Get("is_enabled").(bool),
		StakeholderCommsRestricted: d.Get("stakeholder_comms_restricted").(bool),
		OutgoingCommsRestricted:    d.Get("outgoing_comms_restricted").(bool),
		UserProfileRestricted:      d.Get("user_profile_restricted").(bool),
		UserInviteRestricted:       d.Get("user_invite_restricted").(bool),
	}
}

func resourceCreateRestrictedEmailDomain(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	created, err := apiclient.RestrictedEmailDomain.CreateRestrictedEmailDomain(expandRestrictedEmailDomain(d))
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadRestrictedEmailDomain(ctx, d, m)
}

func resourceUpdateRestrictedEmailDomain(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if _, err := apiclient.RestrictedEmailDomain.UpdateRestrictedEmailDomain(d.Id(), expandRestrictedEmailDomain(d)); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadRestrictedEmailDomain(ctx, d, m)
}

func resourceReadRestrictedEmailDomain(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	domain, err := apiclient.RestrictedEmailDomain.GetRestrictedEmailDomain(d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	d.Set("domain", domain.Domain)
	d.Set("is_enabled", domain.IsEnabled)
	d.Set("stakeholder_comms_restricted", domain.StakeholderCommsRestricted)
	d.Set("outgoing_comms_restricted", domain.OutgoingCommsRestricted)
	d.Set("user_profile_restricted", domain.UserProfileRestricted)
	d.Set("user_invite_restricted", domain.UserInviteRestricted)
	return nil
}

func resourceDeleteRestrictedEmailDomain(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.RestrictedEmailDomain.DeleteRestrictedEmailDomain(d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceRestrictedEmailDomainImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	return importByUUID(d, "restricted_email_domain_id")
}

package zenduty

import (
	"context"
	"fmt"
	"strings"

	"github.com/Zenduty/zenduty-go-sdk/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceScheduleOverride() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreateScheduleOverride,
		ReadContext:   resourceReadScheduleOverride,
		UpdateContext: resourceUpdateScheduleOverride,
		DeleteContext: resourceDeleteScheduleOverride,
		Importer: &schema.ResourceImporter{
			State: resourceScheduleOverrideImporter,
		},
		Description: "One override on a schedule, managed on its own. It does not touch the schedule's other overrides. Do not also declare overrides blocks on the zenduty_schedules resource of the same schedule: those are authoritative and would remove this one.",
		Schema: map[string]*schema.Schema{
			"team_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"schedule_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"user": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateUserName(),
				Description:      "Username of the user who covers the period.",
			},
			"start_time": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateLocalTime(),
				Description:      "Start of the override as YYYY-MM-DD HH:MM in time_zone.",
			},
			"end_time": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: ValidateLocalTime(),
				Description:      "End of the override as YYYY-MM-DD HH:MM in time_zone. The API refuses to create an override that has already ended.",
			},
			"time_zone": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "UTC",
				ValidateDiagFunc: ValidateTimeZone(),
				Description:      "IANA time zone the times are expressed in, e.g. the time_zone of the schedule. Defaults to UTC.",
			},
			"name": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"schedule_layer": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: ValidateUUID(),
				Description:      "unique_id of the layer the override is limited to. When unset the override covers the whole schedule.",
			},
		},
	}
}

func scheduleOverrideZone(d *schema.ResourceData) string {
	// an imported override has no time_zone in state yet
	if zone := d.Get("time_zone").(string); zone != "" {
		return zone
	}
	return "UTC"
}

func expandScheduleOverride(d *schema.ResourceData) (*client.Overrides, error) {
	start, end, err := localPeriodToAPI("start_time", d.Get("start_time").(string), "end_time", d.Get("end_time").(string), scheduleOverrideZone(d))
	if err != nil {
		return nil, err
	}
	// always sent: an empty value turns a layer override back into a
	// schedule-wide one
	layer := d.Get("schedule_layer").(string)
	return &client.Overrides{
		Name:          d.Get("name").(string),
		User:          d.Get("user").(string),
		StartTime:     start,
		EndTime:       end,
		ScheduleLayer: &layer,
	}, nil
}

func resourceCreateScheduleOverride(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	override, err := expandScheduleOverride(d)
	if err != nil {
		return diag.FromErr(err)
	}
	created, err := apiclient.Schedules.CreateOverride(d.Get("team_id").(string), d.Get("schedule_id").(string), override)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(created.UniqueID)
	return resourceReadScheduleOverride(ctx, d, m)
}

func resourceUpdateScheduleOverride(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	override, err := expandScheduleOverride(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if _, err := apiclient.Schedules.UpdateOverride(d.Get("team_id").(string), d.Get("schedule_id").(string), d.Id(), override); err != nil {
		return diag.FromErr(err)
	}
	return resourceReadScheduleOverride(ctx, d, m)
}

func resourceReadScheduleOverride(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	override, err := apiclient.Schedules.GetOverride(d.Get("team_id").(string), d.Get("schedule_id").(string), d.Id())
	if err != nil {
		return handleReadError(d, err)
	}
	zone := scheduleOverrideZone(d)
	d.Set("time_zone", zone)
	d.Set("name", override.Name)
	d.Set("user", override.User)
	layer := ""
	if override.ScheduleLayer != nil {
		layer = *override.ScheduleLayer
	}
	d.Set("schedule_layer", layer)
	for key, value := range map[string]string{"start_time": override.StartTime, "end_time": override.EndTime} {
		local, convErr := apiTimeToLocal(value, zone)
		if convErr != nil {
			return diag.FromErr(fmt.Errorf("%s: %w", key, convErr))
		}
		d.Set(key, local)
	}
	return nil
}

func resourceDeleteScheduleOverride(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()
	if err := apiclient.Schedules.DeleteOverride(d.Get("team_id").(string), d.Get("schedule_id").(string), d.Id()); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func resourceScheduleOverrideImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 3 || !IsValidUUID(parts[0]) || !IsValidUUID(parts[1]) || !IsValidUUID(parts[2]) {
		return nil, fmt.Errorf("unexpected format of id (%q), expected <team_id>/<schedule_id>/<override_id>", d.Id())
	}
	d.Set("team_id", parts[0])
	d.Set("schedule_id", parts[1])
	d.SetId(parts[2])
	return []*schema.ResourceData{d}, nil
}

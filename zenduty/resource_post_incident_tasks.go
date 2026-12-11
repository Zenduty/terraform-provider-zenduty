package zenduty

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Zenduty/zenduty-go-sdk/client"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourcePostIncidentTasks() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCreatePostIncidentTasks,
		UpdateContext: resourceUpdatePostIncidentTasks,
		DeleteContext: resourceDeletePostIncidentTasks,
		ReadContext:   resourceReadPostIncidentTasks,
		Importer: &schema.ResourceImporter{
			State: resourcePostIncidentTasksImporter,
		},
		Schema: map[string]*schema.Schema{
			"team_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: ValidateUUID(),
			},
			"unique_id": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"title": {
				Type:     schema.TypeString,
				Required: true,
			},
			"description": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"assigned_to": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"status": {
				Type:         schema.TypeInt,
				Optional:     true,
				ValidateFunc: validation.IntBetween(0, 2),
				Default:      0,
			},
			"due_in_time": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"creation_date": {
				Type:     schema.TypeString,
				Computed: true,
			},
			// Computed as well as Optional: with the attribute unset, links
			// made elsewhere (for example in the dashboard) are left alone.
			"incidents": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "unique_ids of the incidents linked to the task. When unset, the task's links are left untouched; when set, the list is authoritative ([] removes every link).",
			},
			"postmortems": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "unique_ids of the postmortems linked to the task. When unset, the task's links are left untouched; when set, the list is authoritative ([] removes every link).",
			},
		},
	}
}

// postIncidentTaskLinkKinds maps the link attributes to their API collection.
var postIncidentTaskLinkKinds = map[string]string{
	"incidents":   client.PostIncidentTaskIncidents,
	"postmortems": client.PostIncidentTaskPostmortems,
}

// syncPostIncidentTaskLinks makes the task's links of one kind match want.
func syncPostIncidentTaskLinks(apiclient *client.Client, team, task, kind string, want *schema.Set) error {
	links, err := apiclient.PostIncidentTask.GetPostIncidentTaskLinks(team, task, kind)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, link := range links {
		have[link.Target()] = true
		if !want.Contains(link.Target()) {
			if err := apiclient.PostIncidentTask.DeletePostIncidentTaskLink(team, task, kind, link.UniqueID); err != nil {
				return err
			}
		}
	}
	for _, target := range want.List() {
		if !have[target.(string)] {
			if _, err := apiclient.PostIncidentTask.CreatePostIncidentTaskLink(team, task, kind, target.(string)); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseDueInTime(timestamp string) string {
	RFC3339local := "2006-01-02T15:04:05Z"
	t, parseErr := time.Parse(RFC3339local, timestamp)
	if parseErr != nil {
		return timestamp
	}
	return t.Format("2006-01-02 15:04")

}

func CreatePostIncidentTask(Ctx context.Context, d *schema.ResourceData, m interface{}) (*client.PostIncidentTaskObj, diag.Diagnostics) {

	newpostincidenttask := &client.PostIncidentTaskObj{}

	if v, ok := d.GetOk("team_id"); ok {
		newpostincidenttask.Team = v.(string)

	}
	if v, ok := d.GetOk("description"); ok {
		newpostincidenttask.Description = v.(string)

	}
	if v, ok := d.GetOk("title"); ok {
		newpostincidenttask.Title = v.(string)
	}
	if v, ok := d.GetOk("assigned_to"); ok {
		newpostincidenttask.AssignedTo = v.(string)
	}
	if v, ok := d.GetOk("status"); ok {
		newpostincidenttask.Status = v.(int)
	}
	if v, ok := d.GetOk("due_in_time"); ok {
		DueInTime := v.(string)
		newpostincidenttask.DueInTime = &DueInTime
		parsedTime, parsedErr := time.Parse("2006-01-02 15:04", v.(string))
		if parsedErr == nil {
			formattedTime := parsedTime.In(time.UTC).Format(time.RFC3339)
			newpostincidenttask.DueInTime = &formattedTime
		} else {
			return nil, diag.FromErr(parsedErr)
		}
	}

	return newpostincidenttask, nil

}

func resourceCreatePostIncidentTasks(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}

	task, createErr := CreatePostIncidentTask(Ctx, d, m)
	if createErr != nil {
		return createErr
	}

	var diags diag.Diagnostics
	incidenttask, err := apiclient.PostIncidentTask.CreatePostIncidentTask(teamID, task)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(incidenttask.UniqueID)
	for attr, kind := range postIncidentTaskLinkKinds {
		if want := d.Get(attr).(*schema.Set); want.Len() > 0 {
			if err := syncPostIncidentTaskLinks(apiclient, teamID, d.Id(), kind, want); err != nil {
				return diag.FromErr(err)
			}
		}
	}

	return diags
}

func resourceUpdatePostIncidentTasks(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}
	task, createErr := CreatePostIncidentTask(Ctx, d, m)
	if createErr != nil {
		return createErr

	}

	_, err := apiclient.PostIncidentTask.UpdatePostIncidentTaskByID(teamID, id, task)
	if err != nil {
		return diag.FromErr(err)
	}
	for attr, kind := range postIncidentTaskLinkKinds {
		if d.HasChange(attr) {
			if err := syncPostIncidentTaskLinks(apiclient, teamID, id, kind, d.Get(attr).(*schema.Set)); err != nil {
				return diag.FromErr(err)
			}
		}
	}
	return resourceReadPostIncidentTasks(Ctx, d, m)
}

func resourceDeletePostIncidentTasks(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if teamID == "" {
		return diag.FromErr(errors.New("team_id is required"))
	}
	var diags diag.Diagnostics
	err := apiclient.PostIncidentTask.DeletePostIncidentTaskByID(teamID, id)
	if err != nil {
		return diag.FromErr(err)
	}
	return diags
}

func resourceReadPostIncidentTasks(Ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	apiclient, _ := m.(*Config).Client()

	teamID := d.Get("team_id").(string)
	id := d.Id()
	if emptyString(teamID) {
		return diag.FromErr(errors.New("team_id is required"))
	}
	var diags diag.Diagnostics
	postincidenttask, err := apiclient.PostIncidentTask.GetPostIncidentTaskByID(teamID, id)
	if err != nil {
		return handleReadError(d, err)
	}

	d.Set("title", postincidenttask.Title)
	d.Set("description", postincidenttask.Description)
	d.Set("assigned_to", postincidenttask.AssignedTo)
	d.Set("status", postincidenttask.Status)
	d.Set("team_id", teamID)
	if postincidenttask.DueInTime != nil {
		d.Set("due_in_time", parseDueInTime(*postincidenttask.DueInTime))
	}
	d.Set("creation_date", postincidenttask.CreationDate)
	d.Set("unique_id", postincidenttask.UniqueID)
	for attr, kind := range postIncidentTaskLinkKinds {
		links, err := apiclient.PostIncidentTask.GetPostIncidentTaskLinks(teamID, id, kind)
		if err != nil {
			return diag.FromErr(err)
		}
		targets := make([]string, 0, len(links))
		for _, link := range links {
			targets = append(targets, link.Target())
		}
		d.Set(attr, targets)
	}

	return diags
}

func resourcePostIncidentTasksImporter(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 2 {
		return nil, fmt.Errorf("unexpected format of id (%q), expected <team_id>/<task_id>", d.Id())
	} else if !IsValidUUID(parts[0]) {
		return nil, fmt.Errorf("invalid team_id (%q)", parts[0])
	} else if !IsValidUUID(parts[1]) {
		return nil, fmt.Errorf("invalid task_id (%q)", parts[1])
	}
	d.Set("team_id", parts[0])
	d.SetId(parts[1])
	return []*schema.ResourceData{d}, nil
}

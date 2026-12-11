---
page_title: "Zenduty Schedule Override"
subcategory: ""
description: |-
    "`zenduty_schedule_override` is a resource to manage one override on a schedule"
---
# zenduty_schedule_override (Resource)
`zenduty_schedule_override` manages one override on a schedule on its own, without touching the schedule's other overrides (for example the ones people create in the dashboard).

Do not combine it with `overrides` blocks on the `zenduty_schedules` resource of the same schedule: once that resource declares any `overrides` block its list is authoritative and removes every other override.

## Example Usage

```hcl
resource "zenduty_schedule_override" "cover" {
  team_id     = zenduty_teams.ops.id
  schedule_id = zenduty_schedules.primary.id
  name        = "Holiday cover"
  user        = data.zenduty_user.cover.users[0].username
  start_time  = "2027-01-15 09:00"
  end_time    = "2027-01-16 09:00"
  time_zone   = zenduty_schedules.primary.time_zone

  # limit the override to one layer; leave out to cover the whole schedule
  schedule_layer = zenduty_schedules.primary.layers[0].unique_id
}
```

## Argument Reference

* `team_id` (Required, Forces new resource) - The unique_id of the team.
* `schedule_id` (Required, Forces new resource) - The unique_id of the schedule.
* `user` (Required) - Username of the user who covers the period. The user must be a member of the team.
* `start_time` (Required) - Start as `YYYY-MM-DD HH:MM` in `time_zone`.
* `end_time` (Required) - End as `YYYY-MM-DD HH:MM` in `time_zone`, after `start_time`. The API refuses to create an override that has already ended.
* `time_zone` (Optional) - IANA time zone the times are expressed in, e.g. `UTC` or `Europe/Berlin`. Defaults to `UTC`.
* `name` (Optional) - Name of the override.
* `schedule_layer` (Optional) - unique_id of the layer the override is limited to. When unset the override covers the whole schedule. Two overrides on the same layer may not overlap.

## Attributes Reference

* `id` - The unique_id of the override.

## Import

```hcl
resource "zenduty_schedule_override" "cover" {

}
```

`$ terraform import zenduty_schedule_override.cover team_id/schedule_id/override_id`

`$ terraform state show zenduty_schedule_override.cover`

`* copy the output data and paste inside zenduty_schedule_override.cover resource block and remove the id attribute`

`$ terraform plan` to verify the import

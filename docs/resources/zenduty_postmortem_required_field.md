---
page_title: "Zenduty Postmortem Required Field"
subcategory: ""
description: |-
    "`zenduty_postmortem_required_field` is a resource to make a team require a custom postmortem field"
---
# zenduty_postmortem_required_field (Resource)
`zenduty_postmortem_required_field` makes one team require a custom postmortem field (`zenduty_postmortem_field`) in its postmortems.

Only account owners and admins can manage these.

## Example Usage

```hcl
resource "zenduty_postmortem_required_field" "region" {
  team_id = zenduty_teams.ops.id
  field   = zenduty_postmortem_field.region.id
}
```

## Argument Reference

* `team_id` (Required, Forces new resource) - The unique_id of the team.
* `field` (Required, Forces new resource) - The unique_id of the `zenduty_postmortem_field` the team requires.

The API has no update for a requirement, so changing either argument replaces it.

## Attributes Reference

* `id` - The unique_id of the postmortem required field.

## Import

```hcl
resource "zenduty_postmortem_required_field" "example" {

}
```

`$ terraform import zenduty_postmortem_required_field.example team_id/required_field_id`

`$ terraform state show zenduty_postmortem_required_field.example`

`* copy the output data and paste inside zenduty_postmortem_required_field.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

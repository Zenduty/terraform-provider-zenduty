---
page_title: "Zenduty Postmortem Field"
subcategory: ""
description: |-
    "`zenduty_postmortem_field` is a resource to manage a custom postmortem field of the account"
---
# zenduty_postmortem_field (Resource)
`zenduty_postmortem_field` manages a custom postmortem field of the account. Use `zenduty_postmortem_required_field` to make a team require it.

Only account owners and admins can manage these.

## Example Usage

```hcl
resource "zenduty_postmortem_field" "region" {
  field_name = "Affected region"
}

resource "zenduty_postmortem_required_field" "region" {
  team_id = zenduty_teams.ops.id
  field   = zenduty_postmortem_field.region.id
}
```

## Argument Reference

* `field_name` (Required) - Name of the field.
* `field_type` (Optional)(Number) - Type of the field: `0` string (default), `1` boolean, `2` integer, `3` date.
* `max_characters` (Optional)(Number) - Longest value the field takes. Defaults to `256`.

## Attributes Reference

* `id` - The unique_id of the postmortem field.

## Import

```hcl
resource "zenduty_postmortem_field" "example" {

}
```

`$ terraform import zenduty_postmortem_field.example postmortem_field_id`

`$ terraform state show zenduty_postmortem_field.example`

`* copy the output data and paste inside zenduty_postmortem_field.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

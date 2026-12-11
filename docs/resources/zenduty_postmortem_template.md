---
page_title: "Zenduty Postmortem Template"
subcategory: ""
description: |-
    "`zenduty_postmortem_template` is a resource to manage a postmortem template of one team"
---
# zenduty_postmortem_template (Resource)
`zenduty_postmortem_template` manages a postmortem template of one team.

## Example Usage

```hcl
resource "zenduty_postmortem_template" "default" {
  team_id   = zenduty_teams.ops.id
  title     = "Default postmortem"
  template  = "## Summary\n\n## Timeline\n\n## Root cause\n"
  is_active = true
}
```

## Argument Reference

* `team_id` (Required, Forces new resource) - The unique_id of the team.
* `title` (Required) - Title of the template.
* `template` (Optional) - Body of the template.
* `is_active` (Optional)(bool) - Whether the template is active. Defaults to `false`, as in the API.

## Attributes Reference

* `id` - The unique_id of the postmortem template.

## Import

```hcl
resource "zenduty_postmortem_template" "example" {

}
```

`$ terraform import zenduty_postmortem_template.example team_id/postmortem_template_id`

`$ terraform state show zenduty_postmortem_template.example`

`* copy the output data and paste inside zenduty_postmortem_template.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

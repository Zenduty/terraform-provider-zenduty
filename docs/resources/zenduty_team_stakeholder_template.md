---
page_title: "Zenduty Team Stakeholder Template"
subcategory: ""
description: |-
    "`zenduty_team_stakeholder_template` is a resource to manage a stakeholder update template of one team"
---
# zenduty_team_stakeholder_template (Resource)
`zenduty_team_stakeholder_template` manages a stakeholder update template of one team. Use `zenduty_account_stakeholder_template` for a template every team can use.

## Example Usage

```hcl
resource "zenduty_team_stakeholder_template" "outage" {
  team_id  = zenduty_teams.ops.id
  title    = "Outage update"
  subject  = "We are investigating an outage"
  template = "Our team is looking into the issue and will post an update within 30 minutes."
}
```

## Argument Reference

* `team_id` (Required, Forces new resource) - The unique_id of the team.
* `title` (Required) - Title of the template.
* `subject` (Optional) - Subject line of the stakeholder update.
* `template` (Optional) - Body of the stakeholder update.

## Attributes Reference

* `id` - The unique_id of the team stakeholder template.

## Import

```hcl
resource "zenduty_team_stakeholder_template" "example" {

}
```

`$ terraform import zenduty_team_stakeholder_template.example team_id/stakeholder_template_id`

`$ terraform state show zenduty_team_stakeholder_template.example`

`* copy the output data and paste inside zenduty_team_stakeholder_template.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

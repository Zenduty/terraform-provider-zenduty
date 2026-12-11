---
page_title: "Zenduty Notification Rule Template"
subcategory: ""
description: |-
    "`zenduty_notification_rule_template` is a resource to manage one step of the account's default notification rules: the rules a new user of the account starts with"
---
# zenduty_notification_rule_template (Resource)
`zenduty_notification_rule_template` manages one step of the account's default notification rules: the rules a new user of the account starts with. Use `zenduty_notification_rules` for the rules of one existing user.

Only account owners and admins can manage these.

## Example Usage

```hcl
# new users get a push notification at once and a phone call after 5 minutes
resource "zenduty_notification_rule_template" "push" {
  urgency      = 1
  contact_type = 6
}

resource "zenduty_notification_rule_template" "call" {
  urgency      = 1
  contact_type = 3
  start_delay  = 5
}
```

## Argument Reference

* `urgency` (Required)(Number) - Urgency of the incidents the step applies to: `0` (low) or `1` (high).
* `contact_type` (Required)(Number) - How the user is notified: `1` email, `2` sms, `3` phone, `4` slack, `5` msteams, `6` push, `7` gchat.
* `start_delay` (Optional)(Number) - Minutes after the incident is assigned before this notification is sent. Defaults to `0`.

The combination of `urgency`, `contact_type` and `start_delay` must be unique in the account.

## Attributes Reference

* `id` - The unique_id of the notification rule template.

## Import

```hcl
resource "zenduty_notification_rule_template" "example" {

}
```

`$ terraform import zenduty_notification_rule_template.example notification_rule_template_id`

`$ terraform state show zenduty_notification_rule_template.example`

`* copy the output data and paste inside zenduty_notification_rule_template.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

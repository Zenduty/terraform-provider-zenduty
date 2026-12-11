---
page_title: "Zenduty Restricted Email Domain"
subcategory: ""
description: |-
    "`zenduty_restricted_email_domain` is a resource to manage an email domain the account allows"
---
# zenduty_restricted_email_domain (Resource)
`zenduty_restricted_email_domain` manages an email domain the account allows. Each flag below is a kind of email. While no enabled domain sets a flag, that kind of email is unrestricted; once one does, addresses of that kind must be on one of the enabled domains that set it.

Only account owners and admins can manage these.

## Example Usage

```hcl
resource "zenduty_restricted_email_domain" "company" {
  domain                 = "example.com"
  is_enabled             = true
  user_invite_restricted = true
}
```

## Argument Reference

* `domain` (Required) - The email domain, e.g. `example.com`. Unique in the account.
* `is_enabled` (Optional)(bool) - Whether the domain is in effect. Defaults to `false`, as in the API.
* `stakeholder_comms_restricted` (Optional)(bool) - Allow the domain for stakeholder updates. Defaults to `false`.
* `outgoing_comms_restricted` (Optional)(bool) - Allow the domain for outgoing email integrations. Defaults to `false`.
* `user_profile_restricted` (Optional)(bool) - Allow the domain for the email addresses of user profiles. Defaults to `false`.
* `user_invite_restricted` (Optional)(bool) - Allow the domain for user invitations. Defaults to `false`.

## Attributes Reference

* `id` - The unique_id of the restricted email domain.

## Import

```hcl
resource "zenduty_restricted_email_domain" "example" {

}
```

`$ terraform import zenduty_restricted_email_domain.example restricted_email_domain_id`

`$ terraform state show zenduty_restricted_email_domain.example`

`* copy the output data and paste inside zenduty_restricted_email_domain.example resource block and remove the id attribute`

`$ terraform plan` to verify the import

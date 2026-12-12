---
subcategory: "IAM (Identity & Access Management)"
layout: "aws"
page_title: "AWS: aws_iam_workload_identity_provider"
description: |-
  Manages an IAM Workload Identity Provider.
---

# Resource: aws_iam_workload_identity_provider

Manages an IAM Workload Identity Provider, which defines the naming scheme and trust boundary for workload identities.

-> **Note:** Agent and workload identity is an [IAM preview feature](https://docs.aws.amazon.com/IAM/latest/UserGuide/agent-workload-identity.html).

Remove any workload identity templates and X.509 outbound signers attached to the provider before deleting it.

## Example Usage

```terraform
resource "aws_iam_workload_identity_provider" "example" {
  provider_name            = "example-payments"
  scheme                   = "SPIFFE"
  workload_identity_domain = "example.com"
}
```

## Argument Reference

The following arguments are required:

* `provider_name` - (Required) Provider name, unique within its account or organization scope. Use 1 to 128 letters, digits, underscores, periods, or hyphens. Changing this value forces replacement.
* `scheme` - (Required) Naming scheme for workload identifiers. With `NONE`, identifiers contain only the path. With `SPIFFE`, identifiers use the configured domain. Changing this value forces replacement.

The following arguments are optional:

* `description` - (Optional) Provider description, up to 255 characters. Changing this value forces replacement.
* `resource_scope` - (Optional) Scope in which to create the provider. Allowed values are `ACCOUNT` and `ORGANIZATION`. Default value is `ACCOUNT`. For `ORGANIZATION`, the management account must first [enable organization-level IAM resources](https://docs.aws.amazon.com/IAM/latest/APIReference/API_EnableOrganizationLevelResources.html). Changing this value forces replacement.
* `tags` - (Optional) Map of tags to assign to the resource. If configured with a provider `default_tags` configuration block, tags with matching keys will overwrite those defined at the provider level.
* `workload_identity_domain` - (Optional) Lowercase domain, up to 64 characters, used as the root of the workload identifiers. Required when `scheme` is `SPIFFE`. Omit when `scheme` is `NONE`. Changing this value forces replacement.

## Attribute Reference

This resource exports the following attributes in addition to the arguments above:

* `arn` - ARN of the provider.
* `create_date` - Creation timestamp in RFC 3339 format.
* `provider_id` - Unique ID assigned to the provider by IAM.
* `tags_all` - Map of tags assigned to the resource, including those inherited from the provider `default_tags` configuration block.

## Timeouts

[Configuration options](https://developer.hashicorp.com/terraform/language/resources/configure#define-operation-timeouts):

* `delete` - (Default `5m`)

## Import

In Terraform v1.12.0 and later, the [`import` block](https://developer.hashicorp.com/terraform/language/import) can import IAM Workload Identity Providers using the provider ARN in the `identity` argument. For organization-scoped providers, the ARN contains the organization ID in place of the account ID.

```terraform
import {
  to = aws_iam_workload_identity_provider.example
  identity = {
    arn = "arn:aws:iam::123456789012:workload-identity-provider/example-payments"
  }
}
```

### Identity Schema

#### Required

- `arn` (String) ARN of the IAM Workload Identity Provider.

In Terraform v1.5.0 and later, use an `import` block with the provider ARN as the `id` argument.

```terraform
import {
  to = aws_iam_workload_identity_provider.example
  id = "arn:aws:iam::123456789012:workload-identity-provider/example-payments"
}
```

Using `terraform import`, import the provider using its ARN.

```console
% terraform import aws_iam_workload_identity_provider.example arn:aws:iam::123456789012:workload-identity-provider/example-payments
```

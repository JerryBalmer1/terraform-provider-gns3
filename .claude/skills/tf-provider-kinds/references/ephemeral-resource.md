# Ephemeral resource

Up: [tf-provider-kinds](../SKILL.md)

See also: [resource](resource.md), [data-source](data-source.md), [function](function.md), [action](action.md), [list-resource](list-resource.md)

## Status in this repo

terraform-provider-gns3 has **no ephemeral resource**, so this repo has no skeleton to copy. Nothing below has been compiled or tested here. The interfaces are copied from the `go doc` output of the pinned `terraform-plugin-framework v1.19.0`. The implementation pattern is **unverified**.

## Interfaces (pinned go doc)

```go
// package ephemeral
type EphemeralResource interface {
	Metadata(context.Context, MetadataRequest, *MetadataResponse)
	Schema(context.Context, SchemaRequest, *SchemaResponse)
	Open(context.Context, OpenRequest, *OpenResponse)
}

type EphemeralResourceWithConfigure interface {
	EphemeralResource
	Configure(context.Context, ConfigureRequest, *ConfigureResponse)
}

type EphemeralResourceWithRenew interface {
	EphemeralResource
	Renew(context.Context, RenewRequest, *RenewResponse)
}

type EphemeralResourceWithClose interface {
	EphemeralResource
	Close(context.Context, CloseRequest, *CloseResponse)
}

// package provider
type ProviderWithEphemeralResources interface {
	Provider
	EphemeralResources(context.Context) []func() ephemeral.EphemeralResource
}
```

From the same docs:

- Ephemeral resources need Terraform 1.10 or later.
- Their values are not saved in the plan or state.
- `Renew` can't return new result data. It suits leases that are renewed without their data changing.
- `ephemeral.ConfigureRequest.ProviderData` is whatever the provider's `Configure` set in `provider.ConfigureResponse.EphemeralResourceData`. This repo's `Configure` in [provider.go](../../../../internal/provider/provider.go) doesn't set that field. A gns3 ephemeral resource would need `resp.EphemeralResourceData = c` added there.
- The schema package is `ephemeral/schema`.

## Testing

Unverified here. The pinned `terraform-plugin-testing v1.16.0` has `echoprovider`, a protocol v6 provider "only meant for provider acceptance testing of data that cannot be stored in Terraform artifacts (plan/state), such as an ephemeral resource". The pinned `tfversion` has `Version1_10_0` for `SkipBelow`.

## When gns3 would use one

GNS3 2.2 (API v2) uses HTTP Basic auth and has no short-lived credentials to open. The JWT for a future v3 client (`Config.Token`) is a candidate. That is a design question for the owner, not a decided plan.

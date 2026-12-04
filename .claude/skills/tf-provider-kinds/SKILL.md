---
# generic: copy to any terraform-plugin-framework provider repo; terraform-provider-gns3 is the worked example
name: tf-provider-kinds
description: Use when adding or reviewing a resource, data source, action, ephemeral resource, function or list resource in a Terraform provider, or when deciding which of the six kinds a new feature should be.
---

## When to use

Before you add a new component to the provider, and when you review one. Read the reference file for the kind first. It holds the Go skeleton copied from this repo.

## Sources and verification

- **Framework facts** (interfaces, provider methods, Terraform minimums) come from the `go doc` output of the **pinned** modules in [go.mod](../../../go.mod): `terraform-plugin-framework v1.19.0` and `terraform-plugin-testing v1.16.0`.
- **Repo facts** come from the files linked below. Worked example, labelled as such: terraform-provider-gns3.
- **First framework release** that added each kind: unverified. Every kind below is present in v1.19.0. The release that introduced it has not been checked.
- **Framework minimum** in the table means "works with the pin". It is not a historical floor.

## The six kinds

| Kind | What it is | Pick it over the others when | Terraform minimum | Go interface | Provider method |
|---|---|---|---|---|---|
| Resource | A managed remote object with a create, read, update and delete lifecycle, kept in state. | Terraform should own the object's lifecycle. | Protocol 6 (see [terraform-registry-manifest.json](../../../terraform-registry-manifest.json)): unverified which Terraform release is the floor. CI tests 1.14.x and latest. | `resource.Resource` (+ `ResourceWithConfigure`, `ResourceWithImportState`, `ResourceWithModifyPlan`, `ResourceWithIdentity`, `ResourceWithConfigValidators`) | `Resources` (on `provider.Provider`) |
| Resource identity | A separate identity object stored beside a resource's state, used by `import` blocks and list results. | The resource has a stable unique key (an ID or a compound key) that an import or `terraform query` should use. | 1.12 for an `import` block's `identity` (go doc `resource.ImportStatePassthroughWithIdentity`) | `resource.ResourceWithIdentity` (`IdentitySchema`) | (on the resource) |
| Write-only attribute | A resource attribute whose value Terraform never stores in plan or state. | A secret is sent on create or update and never needs reading back. | 1.11 (go doc `resource/schema.StringAttribute.WriteOnly`) | `WriteOnly: true` on a schema attribute; needs `Optional` or `Required`; not with `Computed` | (on the resource) |
| Data source | A read-only lookup evaluated during plan. | The object exists already and Terraform only reads it. | as for resources: unverified | `datasource.DataSource` (+ `DataSourceWithConfigure`, `DataSourceWithConfigValidators`) | `DataSources` (on `provider.Provider`) |
| Ephemeral resource | A value opened for one run that is never written to plan or state. It can implement `Renew` and `Close`. | A short-lived credential or lease should not land in state. | 1.10 (go doc `provider.ProviderWithEphemeralResources`) | `ephemeral.EphemeralResource` (+ `...WithConfigure`, `...WithRenew`, `...WithClose`) | `EphemeralResources` (`provider.ProviderWithEphemeralResources`) |
| Provider-defined function | A pure computation called as `provider::<name>::<fn>(...)`. | A value can be computed without calling the remote API. | 1.8 (go doc `provider.ProviderWithFunctions`) | `function.Function` | `Functions` (`provider.ProviderWithFunctions`) |
| Action | An ad-hoc side effect with no state, run from `lifecycle { action_trigger { ... } }` or `terraform apply -invoke=action.<type>.<name>`. | Something should happen (start, stop, snapshot) without being a managed object. | 1.14 (go doc `provider.ProviderWithActions`) | `action.Action` (+ `ActionWithConfigure`) | `Actions` (`provider.ProviderWithActions`) |
| List resource | Lists instances of a managed resource type for `terraform query` (`.tfquery.hcl`). It shares the resource's type name. | Users should find and adopt existing objects. | 1.14. The pinned go doc for `ProviderWithListResources` states no Terraform version. The 1.14 comes from this repo: `Invoke-Build Preflight`, `listQueryVersion` in [project_list_test.go](../../../internal/provider/project_list_test.go), and [CHANGELOG.md](../../../CHANGELOG.md). | `list.ListResource` (+ `ListResourceWithConfigure`) | `ListResources` (`provider.ProviderWithListResources`) |

Rules of thumb:

- A thing with a lifecycle is a resource. Reading only is a data source. A side effect is an action. A secret for this run is an ephemeral resource. Pure computation is a function. Finding existing objects is a list resource.
- A new kind needs Terraform 1.14+ (actions, list resources) and is a non-breaking addition. Configurations that don't use it keep working on older Terraform (see [tf-provider-release](../tf-provider-release/SKILL.md)).

## Where each kind lives in this repo (worked example)

| Kind | Files | Registered in |
|---|---|---|
| Resource (+ identity) | `internal/provider/<name>_resource.go`: [project_resource.go](../../../internal/provider/project_resource.go), node, link, image, template | `Resources` in [provider.go](../../../internal/provider/provider.go) |
| Write-only attribute | none in this repo | none |
| Data source | `internal/provider/<name>_data_source.go`: [version_data_source.go](../../../internal/provider/version_data_source.go), template, compute, project, image | `DataSources` in [provider.go](../../../internal/provider/provider.go) |
| Ephemeral resource | none in this repo | none |
| Function | [functions.go](../../../internal/provider/functions.go) (`console_address`, `node_name`) | [functions_provider.go](../../../internal/provider/functions_provider.go) |
| Action | [nodes_action.go](../../../internal/provider/nodes_action.go) (start, stop, suspend, reload), [snapshot_action.go](../../../internal/provider/snapshot_action.go) | [actions_provider.go](../../../internal/provider/actions_provider.go) |
| List resource | [project_list.go](../../../internal/provider/project_list.go), [node_list.go](../../../internal/provider/node_list.go), [template_list.go](../../../internal/provider/template_list.go). Each one reuses its resource's struct. | [list_provider.go](../../../internal/provider/list_provider.go) |

[actions_provider.go](../../../internal/provider/actions_provider.go) asserts `provider.ProviderWithActions`, `ProviderWithListResources` and `ProviderWithFunctions` at compile time. `Configure` in [provider.go](../../../internal/provider/provider.go) sets `ResourceData`, `DataSourceData`, `ActionData` and `ListResourceData`. It does not set `EphemeralResourceData`, because the repo has no ephemeral resources. Functions get no provider data (see [tf-provider-go](../tf-provider-go/SKILL.md)).

## Test pattern per kind

All of these use the fake server and `terraform-plugin-testing`. [tf-provider-testing](../tf-provider-testing/SKILL.md) has the details.

| Kind | Pattern in this repo | Version gate |
|---|---|---|
| Resource | `<name>TestCase(env)`, run by `Test<Name>` (`resource.UnitTest` on `unitEnv`) and `TestAcc<Name>` (`resource.Test` on `accEnv`) | none |
| Identity | [resource_identity_test.go](../../../internal/provider/resource_identity_test.go), [upgrade_identity_test.go](../../../internal/provider/upgrade_identity_test.go) | `tfversion.SkipBelow(tfversion.Version1_12_0)` |
| Data source | [compute_data_source_test.go](../../../internal/provider/compute_data_source_test.go) | none |
| Ephemeral resource | none in this repo. The pinned plugin-testing has `echoprovider` for this ("only meant for provider acceptance testing of data that cannot be stored in Terraform artifacts"); usage here is unverified. | `Version1_10_0` exists in the pinned `tfversion`; usage here is unverified |
| Function | [functions_test.go](../../../internal/provider/functions_test.go): table tests that call `Run` directly, plus `TestFunctionsConfig` through outputs | `tfversion.SkipBelow(tfversion.Version1_8_0)` |
| Action | [nodes_action_test.go](../../../internal/provider/nodes_action_test.go), [snapshot_action_test.go](../../../internal/provider/snapshot_action_test.go): `action_trigger { events = [after_create] ... }` in the config, then check the server | `tfversion.SkipBelow(tfversion.Version1_14_0)` |
| List resource | [project_list_test.go](../../../internal/provider/project_list_test.go): a step with `Query: true` and `QueryResultChecks` | `listQueryVersion` (`SkipBelow(Version1_14_0)`) |

## References (one per kind)

- [references/resource.md](references/resource.md) (with identity, and the write-only note)
- [references/data-source.md](references/data-source.md)
- [references/ephemeral-resource.md](references/ephemeral-resource.md)
- [references/function.md](references/function.md)
- [references/action.md](references/action.md)
- [references/list-resource.md](references/list-resource.md)

## Checklist for a new component

1. Pick the kind with the table above. If two fit, stop and ask.
2. Copy the skeleton from the reference file. Replace everything marked `[gns3]`.
3. Register it with the provider method.
4. Add `examples/<kind dir>/<type>/...` (the file names are in [tf-provider-layout](../tf-provider-layout/SKILL.md)). Then run the [docs](../docs/SKILL.md) skill.
5. Add a unit test and a `TestAcc` twin with the version gate for the kind.
6. Update manual-check-list item 0.1 (the exported type names). See [CLAUDE.md](../../../CLAUDE.md).
7. Add a `## Unreleased` changelog line. Then run [build-and-verify](../build-and-verify/SKILL.md).

## Tools

- `Invoke-Build Preflight`: go, terraform and the plugin module versions. Fails below terraform 1.14.
- `Invoke-Build Test`: unit tests against the fake server.
- `Invoke-Build TestAcc -AutoStart`: acceptance tests against a live server.
- `Invoke-Build Docs`, then `Invoke-Build Test-Docs`.

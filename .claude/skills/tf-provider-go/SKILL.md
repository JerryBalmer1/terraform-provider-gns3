---
# generic: copy to any terraform-plugin-framework provider repo; terraform-provider-gns3 is the worked example
name: tf-provider-go
description: Use when writing or reviewing terraform-plugin-framework Go code in a Terraform provider (types and null/unknown handling, schema attributes, defaults, plan modifiers, validators, diagnostics, Configure and ProviderData wiring, import with identity, ModifyPlan), or when touching go.mod, the Go toolchain, staticcheck or gofmt.
---

## When to use

When you write framework code, and before you add a dependency or change `go.mod`. The kind-specific skeletons are in [tf-provider-kinds](../tf-provider-kinds/SKILL.md).

## Pins

Worked example, labelled as such: the pins in this repo's [go.mod](../../../go.mod).

| Module | Version |
|---|---|
| `go` directive | `1.25.8` (no `toolchain` line) |
| `terraform-plugin-framework` | v1.19.0 |
| `terraform-plugin-framework-validators` | v0.19.0 |
| `terraform-plugin-framework-jsontypes` | v0.2.0 |
| `terraform-plugin-go` | v0.31.0 |
| `terraform-plugin-testing` | v1.16.0 |
| `terraform-plugin-docs` | v0.25.0 (pinned through [tools/tools.go](../../../tools/tools.go)) |

Check framework behaviour against these versions. `go doc <package>.<Symbol>` run inside the repo resolves to the pinned module.

## Types and values

- **Model fields** use the framework value types with `tfsdk` tags: `types.String`, `types.Int64`, `types.Bool`, `types.Set`, `types.List` (see `projectResourceModel` in [project_resource.go](../../../internal/provider/project_resource.go)).
- **JSON-valued attributes** use `jsontypes.Normalized` with `CustomType: jsontypes.NormalizedType{}`. Examples: node and template `properties`, link `filters` (see [link_resource.go](../../../internal/provider/link_resource.go)).
- **Null and unknown.** Never call `ValueString()` on a value that may be unknown and send the result to the API.
  - `knownString`, `knownInt64` and `knownBool` in [provider.go](../../../internal/provider/provider.go) return `nil` for null or unknown, so optional request fields are left out.
  - `stringOrNull` maps a `*string` from the API back to the model.
- **Sets.** Read them with `ElementsAs(ctx, &slice, false)` after checking `IsNull()` and `IsUnknown()` (see `Invoke` in [nodes_action.go](../../../internal/provider/nodes_action.go)).

## Schema attributes

- **Flags:** `Required`, `Optional`, `Computed`, `Sensitive` (provider `password` and `token`), `MarkdownDescription` (this feeds the generated docs).
- **Defaults:** `booldefault.StaticBool(...)` and `int64default.StaticInt64(...)`, with `Optional: true, Computed: true`. In this repo a default copied from server behaviour names its docs page in a comment (see `Schema` in [project_resource.go](../../../internal/provider/project_resource.go)).
- **Plan modifiers** used here:
  - `stringplanmodifier.UseStateForUnknown()`, and the `int64`, `bool` and `list` variants. Put this on every computed-only attribute.
  - `stringplanmodifier.RequiresReplace()` and `listplanmodifier.RequiresReplace()`.
  - `stringplanmodifier.RequiresReplaceIfConfigured()` (node `compute_id`).
- **Write-only** (`WriteOnly: true`): not used in this repo, so unverified here. Pinned go doc: Terraform 1.11+; needs `Optional` or `Required`; not with `Computed`.

## Validators (framework-validators v0.19.0)

- **Attribute:**
  - `stringvalidator.OneOf`, `RegexMatches`, `NoneOf`, `LengthAtLeast` (see [image_resource.go](../../../internal/provider/image_resource.go) and [template_resource.go](../../../internal/provider/template_resource.go))
  - `listvalidator.SizeBetween(2, 2)` (the link's `node` list-nested block: exactly two ends)
- **Config-level**, from `ConfigValidators`:
  - `resourcevalidator.ExactlyOneOf` and `resourcevalidator.Conflicting` (see [node_resource.go](../../../internal/provider/node_resource.go))
  - `datasourcevalidator.ExactlyOneOf` (see [template_data_source.go](../../../internal/provider/template_data_source.go))

## Diagnostics

- **Errors:** `resp.Diagnostics.AddError(summary, err.Error())`. This repo's rule: pass `err.Error()` through unchanged. `*gns3.APIError` already names the method, endpoint, status, server message and request body.
- **Attribute-scoped:** `AddAttributeError(path.Root("port"), ...)`, `AddAttributeWarning(...)`. Warnings: `AddWarning`.
- **Pattern:** `resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)`, then `if resp.Diagnostics.HasError() { return }`.
- **No swallowed errors.**
  - A 404 on delete counts as "already gone".
  - A 404 on read means `resp.State.RemoveResource(ctx)`, except for a node or link in a closed project (`explainMissing` in [provider.go](../../../internal/provider/provider.go)).
  - A closed project answers every single-node and single-link call with 403 "The project is not opened" on GNS3 2.2.61, not 404. Calls on a node or link go through `openerOf(client).retry(...)` and the actions through `ensureOpen(...)` ([project_open.go](../../../internal/provider/project_open.go)): with the provider's `open_closed_projects` true (the default) they open a closed project whose `auto_start` is false (once per project, one warning) and retry; an `auto_start = true` project is never opened and fails with an error that says why. See `docs/api-drift.md`, "Closed projects (2.2.61)".
- **Functions** report through `resp.Error` with `function.NewArgumentFuncError(pos, msg)`, not through Diagnostics.

## Configure and ProviderData wiring

- **Provider side.** The provider's `Configure` builds one client and hands it to every kind through `provider.ConfigureResponse` (see `Configure` in [provider.go](../../../internal/provider/provider.go)):

  ```go
  resp.ResourceData = c
  resp.DataSourceData = c
  resp.ActionData = c
  resp.ListResourceData = c
  // resp.EphemeralResourceData = c   // not set here: the repo has no ephemeral resources
  ```

- **Component side.** Each component's `Configure` calls `clientFrom(req.ProviderData, &resp.Diagnostics)`, which:
  - returns `nil` without error when `ProviderData` is nil (validation runs before provider Configure);
  - adds an error when `ProviderData` holds an unexpected type.
- **List resources** reuse the resource's `Configure`. Pinned go doc: `ListResourceWithConfigure.Configure` takes `resource.ConfigureRequest`.
- **Functions** get no provider data.
- **Test hook.** `gns3Provider.newClient` is replaceable in tests. Provider `Configure` calls `GET /v2/version` first and fails with "Cannot reach the GNS3 server".

## Import with identity

- **Single-attribute identity:** `resource.ImportStatePassthroughWithIdentity(ctx, path.Root("project_id"), path.Root("project_id"), req, resp)`. Pinned go doc: both attributes must be strings, and the `identity` in an `import` block needs Terraform 1.12+.
- **Compound IDs** parse `req.ID` themselves (`splitImportID`). [tf-provider-kinds/references/resource.md](../tf-provider-kinds/references/resource.md) has the details.
- **Identity in responses.** Set it in Create, Read, Update and list results through a helper that skips a nil `*tfsdk.ResourceIdentity` (`setProjectIdentity`).

## ModifyPlan

Pinned go doc constraints:

1. A non-computed attribute set in config keeps its config value.
2. A known value must not change in later ModifyPlan calls or in Create, Read or Update.
3. An unknown value may stay unknown or become any value.

This repo's rule: when an in-place update can change a computed attribute that `UseStateForUnknown` would otherwise freeze, `ModifyPlan` marks it unknown. Examples: project `filename` on rename; node `ports` and `console` after a `properties` or `console_type` change. Return early when `req.State.Raw.IsNull()` (create) or `req.Plan.Raw.IsNull()` (destroy).

## go.mod, toolchain, staticcheck, gofmt

- **go.mod** says `go 1.25.8`, and CI installs that version (`go-version-file: go.mod`). A newer local Go (1.27 on Jerry's machine) builds it as well.
- **Don't raise the go directive** to suit a tool. Example: goreleaser v2.14.0+ needs go 1.26, which is why the pin stays at v2.13.3 (comment above `$GoreleaserVersion` in [.build.ps1](../../../.build.ps1)).
- **staticcheck v0.7.0** can't read export data from Go 1.27. The `Lint` task therefore runs it with `GOTOOLCHAIN=go1.25.8` set for that one command, and restores the variable afterwards.
- **gofmt** `-l .` must print nothing. `Lint` fails and lists the files when it does.
- **No new dependency** without asking. Tool pins go in `tools/tools.go` only when `go.mod` can take the tool's dependency graph.

## Stop and ask when

- A framework behaviour you rely on isn't in the pinned `go doc` or in this repo's code. Mark it unverified, or ask.
- A change would alter the `gns3.Client` interface for one API version.

## Tools

- `Invoke-Build Lint` (go vet, staticcheck v0.7.0 under go1.25.8, gofmt -l)
- `Invoke-Build Build`, `Invoke-Build Test`
- `Invoke-Build Preflight` (go, terraform, framework and testing module versions)

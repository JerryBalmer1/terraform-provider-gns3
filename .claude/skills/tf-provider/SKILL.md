---
# generic: copy to any terraform-plugin-framework provider repo; terraform-provider-gns3 is the worked example
name: tf-provider
description: Entry point for work on a Terraform provider built on terraform-plugin-framework. Use when adding, changing, testing, documenting or releasing anything in the provider, to pick the leaf skill to load.
---

## When to use

At the start of any provider task. Load only the leaf skills that the task needs.

## Leaf skills

| Skill | Load it when |
|---|---|
| [tf-provider-kinds](../tf-provider-kinds/SKILL.md) | You are adding or reviewing a resource (with identity or write-only attributes), data source, ephemeral resource, provider-defined function, action or list resource, or choosing between them. |
| [tf-provider-layout](../tf-provider-layout/SKILL.md) | You need to know where a file belongs: main.go, internal/provider, the client package, fixtures, examples, templates, generated docs, scenarios, hooks, workflows, GoReleaser. |
| [tf-provider-go](../tf-provider-go/SKILL.md) | You are writing framework Go code: types, schema attributes, plan modifiers, validators, diagnostics, Configure wiring, import, ModifyPlan, the go.mod and toolchain rules, staticcheck and gofmt. |
| [tf-provider-testing](../tf-provider-testing/SKILL.md) | You are writing or running tests: the fake server, fixture replay, acceptance tests, scenarios, probes and fixture recording. |
| [tf-provider-release](../tf-provider-release/SKILL.md) | You are choosing a version, writing the changelog, bumping versions, or preparing a tag. |

Existing task skills that these link to: [build-and-verify](../build-and-verify/SKILL.md), [docs](../docs/SKILL.md), [probe](../probe/SKILL.md), [add-scenario](../add-scenario/SKILL.md), [release-prep](../release-prep/SKILL.md), [report-template](../report-template/SKILL.md).

## Non-negotiable rules

Worked example, labelled as such: these are the rules of terraform-provider-gns3, from its [CLAUDE.md](../../../CLAUDE.md).

- **Edit and stage only.** `git add` is the last git step. Never `git commit`, `git push`, `git tag`, branch, or `goreleaser release`. [.claude/settings.json](../../settings.json) blocks commit, push and tag with a PreToolUse hook.
- **Stop and ask** when a probe disagrees with the docs, when a task fails twice, when the change touches files the prompt did not name, when anything would be deleted, or when a version bump would be breaking.
- **Version-neutral client.** The `gns3.Client` interface in `pkg/gns3` does not change to suit one server API version. A new API version gets a new implementation of the same interface (for example a `v3Client`) and a constructor choice in `provider.go`.
- **Tooling gaps are reported, not worked around.** When an Invoke-Build task exists, run it, never the raw command. When none fits, say so under "Tooling gaps".
- **Every task ends with the [report-template](../report-template/SKILL.md).**

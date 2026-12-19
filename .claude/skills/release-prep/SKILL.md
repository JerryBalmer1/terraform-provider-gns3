---
# generic: copy to any Invoke-Build repo
name: release-prep
description: Prepare a release (changelog heading and date, version bump, docs regen, scenario pin bump, goreleaser check) up to the point where the owner tags. Proposes the version from the changelog and asks the owner to confirm it.
---

## When to use

When asked to prepare, cut or get ready for a release. The owner (Jerry) tags. You never tag, push or run `goreleaser release`.

## Steps

1. Read `CLAUDE.md` and the `## Unreleased` section of `CHANGELOG.md`. Sort each entry into fix, addition, or plan-breaking.
2. **Propose the version** with the pre-1.0 semver rule:
   - patch (0.x.Y): fixes only.
   - minor (0.X.0): any new attribute, resource, data source, action, list resource or provider function (new kinds are non-breaking additions even when they need a newer Terraform, such as 1.14+ for actions and list resources), **or** anything that makes a previously accepted config fail at plan (removed or renamed attribute, changed default, new validation).
   - major (1.0.0): only when the owner declares 1.0.
   Every plan-breaking entry must have its own `Breaking:` line in the changelog; add one where it is missing.
3. **Ask the owner to confirm the version.** Show the proposal and the entries that decided it. Don't edit anything until it is confirmed.
4. Rename `## Unreleased` to `## X.Y.Z - YYYY-MM-DD` (today's date).
5. Bump the version everywhere the repo records it. CLAUDE.md names the places. Example, labelled as such: in terraform-provider-gns3 that is `var version` in `main.go`, the README and CLAUDE.md, manual-check-list item 0.1 and every `test/scenarios/*/main.tf` pin. `Gns3Range` reads the lock-file version it expects from `VERSION`, so it needs no bump.
6. `Invoke-Build Docs`, then `Invoke-Build Test-Docs`.
7. `Invoke-Build GoreleaserCheck`: runs `goreleaser check` (validates the config only, never builds or releases) at the version the task pins, through `go run <module>@<version>`, so the only network access is the Go module proxy. The `Release` task runs it after Test and before the range task. Example, labelled as such: in terraform-provider-gns3 the pin is `$GoreleaserVersion` in `.build.ps1` (v2.13.3, the newest that builds with the `go.mod` Go version), not `tools/tools.go`.
8. Run the build-and-verify skill. Stage the files. Stop: Jerry tags.
9. After the owner has pushed the tag, and only when asked, wait for the release to reach the registry with the repo's registry task, then run the range task in published mode. Example, labelled as such: `Invoke-Build RegistryCheck -Version X.Y.Z` in terraform-provider-gns3. It polls the Terraform Registry every 30 seconds, prints each poll, and fails after `-TimeoutMinutes` (default 15). The [tf-provider-release](../tf-provider-release/SKILL.md) skill has the push order.

## Stop and ask when

- The changelog has no `## Unreleased` section, or an entry's category is unclear.
- The bump is breaking (minor before 1.0 because of a plan-breaking entry, or any major).
- `<RangeTask> -Dev` fails. The `Release` task runs the range task in `-Dev` mode, against a build of this checkout, because the version being tagged is not on the Registry yet. The published mode can only pass for the new version after it is released.

## Report

Use the report-template skill. Put the confirmed version and the deciding entries under Summary, and every `Breaking:` line under "Breaking changes".

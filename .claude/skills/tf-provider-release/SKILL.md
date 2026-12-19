---
# generic: copy to any terraform-plugin-framework provider repo; terraform-provider-gns3 is the worked example
name: tf-provider-release
description: Use when choosing a Terraform provider's next version, writing or reviewing CHANGELOG entries, bumping the recorded version, checking the GoReleaser config, or explaining how a tag becomes a Terraform Registry release (tag, push order, Registry propagation, GPG key and Actions secrets).
---

## When to use

For any question about versions and releases. To prepare a release step by step, run the [release-prep](../release-prep/SKILL.md) skill. This skill explains the rules behind it and what happens after the owner tags. **Agents never tag, push or run `goreleaser release`.**

## Pre-1.0 semver

The full rule is in [release-prep](../release-prep/SKILL.md), step 2. In short:

- **patch:** fixes only.
- **minor:** any new attribute or component kind (actions and list resources count, even though they need Terraform 1.14+), or anything plan-breaking.
- **1.0.0:** only when the owner declares it.

[scripts/Get-NextVersion.ps1](../../../scripts/Get-NextVersion.ps1) prints the next version after [VERSION](../../../VERSION) for `-Bump patch|minor|major`. It has no side effects, and no Invoke-Build task wraps it.

## CHANGELOG conventions

Worked example, labelled as such: [CHANGELOG.md](../../../CHANGELOG.md) in terraform-provider-gns3.

- **Kept by hand.** GoReleaser doesn't generate notes (`changelog.disable: true` in [.goreleaser.yml](../../../.goreleaser.yml)).
- **Unreleased work** goes under `## Unreleased` at the top. Release-prep renames it to `## X.Y.Z - YYYY-MM-DD`.
- **Breaking entries.** Every plan-breaking entry has its own `Breaking:` line.
- **Wording.** Entries name the type, attribute or task, and the Terraform minimum when a feature needs one.

## Where the version is recorded

Every one of these changes in the same task. Worked example, labelled as such:

| Place | Form |
|---|---|
| [VERSION](../../../VERSION) | `0.5.0` |
| [main.go](../../../main.go) | `var version = "0.5.0"` (GoReleaser overrides it with `-X main.version`) |
| [README.md](../../../README.md) | "Registry address `JerryBalmer1/gns3`, version 0.5.0." The version badge reads the Registry live and is not edited. |
| [CLAUDE.md](../../../CLAUDE.md) | "version 0.5.0" in the first paragraph, and the `main.tf` pin in "Scenario tests" |
| [manual-check-list.md](../../../manual-check-list.md) | item 0.1 (provider version and exported type names) |
| `test/scenarios/*/main.tf` | `version = "0.5.0"` for `JerryBalmer1/gns3`; `Gns3Range` (published mode) checks the lock file against `VERSION` |

## Checks before the owner tags

- `Invoke-Build GoreleaserCheck` runs `goreleaser check` at `$GoreleaserVersion` (`v2.13.3`, pinned in [.build.ps1](../../../.build.ps1), not in `tools/tools.go`). It validates the config only.
- `Invoke-Build Release` runs the full chain: `Lint`, `Test`, `GoreleaserCheck`, `Gns3Range -Dev`, `Test-Docs`, and a clean `docs/screenshots` check. The pre-push hook runs it for any tag.

## Tag and push order (the owner does this)

1. **Push `main` first, before any tag exists.** `VERSION` is then ahead of the newest local `v*` tag, so the [pre-push](../../../.githooks/pre-push) hook runs `Lint, Test, Gns3Range -Dev`, which needs nothing from the Registry. A local tag for `VERSION` makes the hook pick published mode instead, and `terraform init` fails until the Registry serves the release ([.githooks/README.md](../../../.githooks/README.md)). If the tag already exists locally, delete it, push `main`, then tag again.
2. **Tag and push the tag.** Put `v<version>` (for example `v0.3.0`) on the pushed release commit, the one that carries the renamed changelog heading and every version bump. [release.yml](../../../.github/workflows/release.yml) triggers on `v*` tags. A tag push runs `Release`, which uses `Gns3Range -Dev`.

## Registry propagation check

- **Wait for it:** after the owner pushes the tag, run `Invoke-Build RegistryCheck -Version X.Y.Z`. It polls `https://registry.terraform.io/v1/providers/JerryBalmer1/gns3` every 30 seconds and prints each poll. It passes once `.version` equals `-Version`, and fails after `-TimeoutMinutes` (default 15). The README badge reads the same URL.
- **Prove it:** then run `Invoke-Build Gns3Range` (published mode). It passes only when `terraform init` can fetch the pinned version and `.terraform.lock.hcl` locks `registry.terraform.io/jerrybalmer1/gns3` at that version. That proves the published release; `main` is already pushed.
- **Propagation time:** `Invoke-Build RegistryCheck` bounds it with `-TimeoutMinutes`. The repo records no measured figure.

## Signing, GPG key and Actions secrets

Names only. Never write a value into the repo.

- **Repository secrets** used by [release.yml](../../../.github/workflows/release.yml):
  - `GPG_PRIVATE_KEY` and `PASSPHRASE`, read by `crazy-max/ghaction-import-gpg`.
  - `GITHUB_TOKEN`, which Actions provides.
- **`GPG_FINGERPRINT`** is an env var set from the import step's `fingerprint` output, not a secret. [.goreleaser.yml](../../../.goreleaser.yml) signs the checksum file with `--local-user {{ .Env.GPG_FINGERPRINT }}`.
- **The Registry needs the matching public key** on the `JerryBalmer1` namespace before the first release ([README.md](../../../README.md), "Release").

## Stop and ask when

- The version is not confirmed by the owner, or a bump is breaking (see [release-prep](../release-prep/SKILL.md)).
- Anything would need a tag, a push or a secret value.

## Tools

- `Invoke-Build GoreleaserCheck`
- `Invoke-Build Release`
- `Invoke-Build Docs`, then `Invoke-Build Test-Docs`
- `Invoke-Build RegistryCheck -Version X.Y.Z [-TimeoutMinutes 15]` (after the tag push)
- `Invoke-Build Gns3Range -Dev` (before the tag), then `Invoke-Build Gns3Range` (after `RegistryCheck` passes)

# Git hooks

Up: [README](../README.md)

| Hook | What it runs |
|---|---|
| `pre-push` | The build before a push: `Release` for a tag, `Lint, Test, <hooks.rangeTask>` for `main` (with `-Dev` when `VERSION` is ahead of the newest `v*` tag, see below), `Lint, Test` for other branches. |
| `pre-commit` (shim for `pre-commit.ps1`) | The staged tree must pass `go vet ./...` and `go test ./...`. |

## Install

Once per clone (`Invoke-Build Setup` does the same):

```powershell
git config core.hooksPath .githooks
```

## What pre-push does on main

The scenarios (`hooks.rangeTask`, `Gns3Range`) run against the released provider on the Registry. The release in `VERSION` is not on the Registry between a version bump and the tag, and the scenarios pin that version, so they would fail at `terraform init`. So the hook compares `VERSION` with the newest `v*` tag (`lib-version.sh`, semantic-version rules, tags that are not versions ignored):

| `VERSION` | Mode | Command |
|---|---|---|
| ahead of the newest tag, or no tag yet | `dev` | `Invoke-Build Gns3Range -Dev` (a build of this checkout) |
| equal to or behind it | `published` | `Invoke-Build Gns3Range` |
| not a version | the push is blocked and says why | |

The hook prints `pre-push: scenarios on main run in <mode> mode: <why>.` before it runs anything, and `PRE_PUSH_DRY_RUN=1` shows the resulting command. A tag push still runs `Release`. It reads the tags of the local clone (no fetch), so a tag created elsewhere and not fetched makes `VERSION` look ahead for as long as it is missing. The comparison is tested with fixed inputs in `internal/githooks/prepush_test.go`; the choice made from the real tags of this clone has not been seen by anyone but a push.

The reverse also happens: a `v*` tag for a new release created in this clone before `main` is pushed makes `VERSION` look released, so the push to `main` runs the scenarios in `published` mode against a release the Registry does not have yet, and they fail at `terraform init` and block the push. Push `main` first and create the tag after it; if the tag already exists locally, delete it (`git tag -d v<version>`), push `main`, then create the tag again and push it. A tag push is not affected, because `Release` always runs the scenarios with `-Dev`.

## What pre-commit does

1. `git write-tree` and `git checkout-index` export the staged tree (the index, not the working tree) to a temp dir. Unstaged edits are not checked.
2. `go vet ./...` and `go test ./...` in that dir.

The temp dir is removed afterwards. A full run takes several minutes (the provider tests dominate).

## Bypass

```powershell
git commit --no-verify
```

skips every hook.

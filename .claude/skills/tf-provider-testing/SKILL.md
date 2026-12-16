---
# generic: copy to any terraform-plugin-framework provider repo; terraform-provider-gns3 is the worked example
name: tf-provider-testing
description: Use when writing, running or reviewing tests for a Terraform provider (fake httptest server, fixture replay, unit and acceptance tests with terraform-plugin-testing, TF_ACC and tfversion gates, scenario tests, probes, fixture recording, mutation checks).
---

## When to use

Whenever you add behaviour that needs a test, when a test fails, or when you decide which layer a check belongs in. To run the full sequence before staging, use [build-and-verify](../build-and-verify/SKILL.md).

## Layers

Worked example, labelled as such: the layers in terraform-provider-gns3, cheapest first.

| Layer | What it proves | Where | Run with |
|---|---|---|---|
| Client fixture replay | The REST client sends the documented request and parses the recorded response | `pkg/gns3/*_test.go`, [fixture_test.go](../../../pkg/gns3/fixture_test.go), `pkg/gns3/testdata/` | `Invoke-Build Test` |
| Provider unit tests | Schema, plan and apply behaviour through real Terraform against an in-memory server | `internal/provider/Test*`, [fakeserver_test.go](../../../internal/provider/fakeserver_test.go) | `Invoke-Build Test` |
| Acceptance tests | The same steps against a live server | `internal/provider/TestAcc*` | `Invoke-Build TestAcc -AutoStart` |
| Scenarios | A real root module against a published or dev build of the provider, checked through the API | `test/scenarios/<name>/` | `Invoke-Build Gns3Range` |
| External importability | `pkg/gns3` builds and works from another module | [test/external](../../../test/external/external_test.go) | `Invoke-Build Test`. The nested module is outside `go test ./...`, so `TestImportableFromOtherModule` in [importable_test.go](../../../pkg/gns3/importable_test.go) runs `go test` inside it |

## Fake server pattern

- **What the fake is.** `fakeGNS3` in [fakeserver_test.go](../../../internal/provider/fakeserver_test.go) is an `httptest.Server` with in-memory maps (projects, nodes, links, templates, files, images, snapshots) behind a mutex.
  - It is built from the controller API docs pages, and corrected where a live 2.2.61 server differs ([docs/api-drift.md](../../../docs/api-drift.md)).
  - It covers what the provider calls and nothing more.
- **One test case, two environments.** A test case is a function of a `testEnv` ([provider_test.go](../../../internal/provider/provider_test.go)):

  ```go
  func TestProjectList(t *testing.T)    { resource.UnitTest(t, projectListTestCase(unitEnv(t))) } // fake
  func TestAccProjectList(t *testing.T) { resource.Test(t, projectListTestCase(accEnv(t))) }      // live, TF_ACC=1
  ```

  - `unitEnv` starts the fake and returns a provider block pointing at it.
  - `accEnv` resolves `GNS3_*` from the environment with the provider's own `resolveConfig`.
  - Checks that read the server use `env.fake` when it is set, or `env.client` otherwise (`checkNodeStatus` in [nodes_action_test.go](../../../internal/provider/nodes_action_test.go)).
- **Providers.** `ProtoV6ProviderFactories: protoV6Factories` serves the provider in-process as `gns3`. The test configs carry no `required_providers` block (see [CLAUDE.md](../../../CLAUDE.md), "Provider source address").
- **Destroy check.** `CheckDestroy: env.checkGone("<type>")` proves that destroy removed every object.
- **Empty plan.** After a fresh apply of every `examples/resources/*/resource.tf` the plan must be empty (`TestExamples`, `TestAccExamples` in [provider_test.go](../../../internal/provider/provider_test.go)).

## Version gates (tfversion)

Pinned `terraform-plugin-testing v1.16.0`. Set `TerraformVersionChecks` on each test case that needs a newer Terraform:

| Feature | Gate | Example |
|---|---|---|
| Functions | `tfversion.SkipBelow(tfversion.Version1_8_0)` | [functions_test.go](../../../internal/provider/functions_test.go) |
| Identity | `tfversion.SkipBelow(tfversion.Version1_12_0)` | [resource_identity_test.go](../../../internal/provider/resource_identity_test.go) |
| Actions, list resources | `tfversion.SkipBelow(tfversion.Version1_14_0)` | [nodes_action_test.go](../../../internal/provider/nodes_action_test.go), `listQueryVersion` in [project_list_test.go](../../../internal/provider/project_list_test.go) |
| Ephemeral resources | `Version1_10_0` exists in the pinned `tfversion`; not used here (unverified) | none |

- **The 1.14 floor.** `Invoke-Build Preflight` fails below Terraform 1.14, and CI's matrix floor is `1.14.x`. In practice the 1.14 gates never skip in this repo. They document the requirement.
- **List resources** test with a step that has `Query: true`, a `.tfquery.hcl` body as `Config`, and `QueryResultChecks` (`querycheck.ExpectLength`, `ExpectIdentity`, `ExpectResourceKnownValues`, ...).
- **Actions** test with `lifecycle { action_trigger { events = [after_create] actions = [...] } }` in the config.

## Acceptance tests (TF_ACC)

- **The gate.** Pinned go doc: `resource.Test` runs only when `TF_ACC` is set; `resource.UnitTest` always runs. That is why `TestAcc*` skip under `Invoke-Build Test`.
- **`Invoke-Build TestAcc`**:
  - sets `TF_ACC=1` and runs `-run TestAcc` in `./internal/provider/`;
  - logs to `acc-run-<timestamp>.log` (gitignored);
  - fails when nothing answers on `-Gns3Host`/`-Gns3Port`.
- **`-AutoStart`** starts an isolated server (config under `$env:TEMP\gns3`) and stops only that server afterwards.
- **Never stop a server you did not start** (see [CLAUDE.md](../../../CLAUDE.md)).

## Fixture replay

- **`replay(t, names...)`** in [fixture_test.go](../../../pkg/gns3/fixture_test.go):
  - starts an `httptest` server that answers the named fixtures in order;
  - fails when a request's method, path or JSON body differs from the fixture;
  - returns a v2 client pointed at that server.
- **`loadFixture`** rejects a `_header` that is neither `hand-written from docs, not recorded` nor `recorded from GNS3 ...`, and rejects an empty `_source`.
- **When an endpoint changes,** re-record its fixture. Don't edit the response by hand.

## Probe and RecordFixture

Follow the [probe](../probe/SKILL.md) skill, which covers:

- an isolated server from `Invoke-Build Gns3Start`;
- `tf-probe-` names;
- the cleanup order;
- `Invoke-Build RecordFixture -Name <area>/<name> -Method <verb> -Path <path> [-Body <json> | -BodyFile <path>] [-Source <docs URL>] [-ExpectStatus <n>] [-Notes <text>]`, which refuses a server Gns3Start didn't start and a new fixture without `-Source`. `-Body` is a JSON request body; `-BodyFile` sends a UTF-8 file's bytes as `application/octet-stream` and records them as the request `text` (node-file writes); the two are alternatives. `-ExpectStatus` records a call meant to fail (for example 403 on a closed project) and writes nothing when the server answers another status. `-Notes` writes the fixture's `_notes` at record time (what differs from the docs sample) and replaces any `_notes` kept from an old fixture;
- recording the finding in `docs/api-drift.md`.

## Scenario harness

Follow the [add-scenario](../add-scenario/SKILL.md) skill and the "Scenario tests" section of [CLAUDE.md](../../../CLAUDE.md). The parts that matter when testing:

- **Files:**
  - `scenario.json`: `name`, `description`, `requires` (`["server"]` or `["server","image"]`), optional `inspect` and `minVersion`.
  - `main.tf`: pins `source = "JerryBalmer1/gns3"`, `version = "<published>"`.
  - `checks.ps1`: `-Server`, `-Outputs`; throws on mismatch.
- **Published mode (the default)** runs the Registry release. It fails unless `.terraform.lock.hcl` locks the pinned version.
- **`-Dev`** builds this checkout into `dev_overrides`. It skips the lock assert and ignores `minVersion`.
- **`minVersion`** above the pin gives `SKIP` in published mode. A skip doesn't fail the run.
- **Stale state** fails the scenario before apply. Clear it with `Invoke-Build Gns3Range -Scenario <name> -Destroy`.
- **`-Quiet`** sends each scenario's output to `$env:TEMP\gns3\range-logs\<scenario>.log`.

## Mutation checks

The repo has **no mutation-testing task or tool**: none in [.build.ps1](../../../.build.ps1), none in `go.mod`. Any procedure here is **unverified**. The manual practice is:

1. Break the behaviour under test in a scratch edit.
2. Run `Invoke-Build Test`. Confirm that a named test fails.
3. Revert the edit.

Because that edits files the prompt may not name, ask first. Report the missing task under "Tooling gaps".

## Stop and ask when

- A test needs a live server and none was started by a build task. Report the step as NOT RUN; never as passed.
- The fake and a live server disagree. [probe](../probe/SKILL.md) first, then ask before you change the fake or the client.
- A test would leave objects on the server that destroy can't remove (images on 2.2).

## Tools

- `Invoke-Build Test`: fixture replay and provider unit tests.
- `Invoke-Build TestAcc -AutoStart`: acceptance tests.
- `Invoke-Build Gns3Range [-Dev] [-Scenario <name>] [-Quiet] [-Inspect | -Destroy]`: scenarios.
- `Invoke-Build Gns3Status`, `Gns3Start`, `Gns3Stop`: the isolated test server.
- `Invoke-Build RecordFixture`: record a fixture from a live call.
- `Invoke-Build Preflight`: confirms terraform is 1.14 or later.
- `Invoke-Build Checklist -Item <n.m>`: one manual-check-list item in a fresh pwsh.

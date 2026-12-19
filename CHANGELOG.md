# Changelog

Maintained by hand. GoReleaser does not generate release notes (`changelog.disable: true`).

## 0.5.0 - 2026-12-18

Partial GNS3 3.x (v3 API) support, tested on 3.0.6: images, the Ethernet switch and cloud node types, drawings, snapshots and a re-login on 401 now work on 3.x, on top of what 0.4.0 started. `gns3_nat`, `gns3_qemu` and the `gns3_compute` data source are **not** ported and fail on a 3.x server with an error that says so. No change for GNS3 2.2.x servers.

- Docs: `docs/api-v3-map.md` now has 54 rows (35 same, 14 changed, 0 removed, 5 new), replacing the 52-row count recorded under 0.4.0 (36 same, 11 changed, 2 removed, 3 new). Its Authentication note and the README "GNS3 3.x" section no longer say there is no re-login: with `username` and `password` set, a 401 logs in once more and repeats the request; a `token` alone is still never refreshed.
- Release prep for 0.5.0 (the `docs/api-v3-map.md` and README re-login fix, this changelog section, the version bump, the scenario pins and the regenerated docs) was done by Claude Code.
- **GNS3 3.x: `gns3_image` (resource and data source), `gns3_ethernet_switch` and `gns3_cloud` now work.** All four ran against GNS3 3.0.6 (`TestAccV3`: `TestAccImageResource`, `TestAccImageResourceSourceURL`, `TestAccImageDataSource`, `TestAccEthernetSwitch*`, `TestAccCloudResource`). No schema changes. Still not on 3.x, and failing with an error that says so: `gns3_nat` and `gns3_qemu` (the 3.0.6 test container cannot create either, so their 3.x behaviour was not seen: no `virbr0` interface, no QEMU) and the `gns3_compute` data source.
  - **Images.** The client uses `/v3/images` (list with `image_type`, upload, and new `GetImage` and `DeleteImage`; `compute_id` is accepted and not sent, and so is `emulator`, which must agree with the type the server detects in the file or the create fails naming both, and the file it uploaded is deleted again). A create reads the name first and adopts an image with the same MD5, refuses a different one, and never uploads over an existing name (the server answers that with a 500). **On 3.x destroying `gns3_image` deletes the image** (it stays on 2.2, which cannot delete); the server's 409, with the templates that use the image, is passed on. Changing `md5sum` deletes the old image and uploads the new one. `path` is the absolute path on the server on 3.x (the file name on 2.2); `md5sum` and `filesize` are the same for the same file.
  - **`gns3_ethernet_switch`.** A 3.x server shows `ethertype` `0x8100` on every port (access and dot1q too), which made the apply fail with "inconsistent result"; it is now read as unset except on a `qinq` port that sets it.
  - **`gns3_cloud`.** A 3.x server numbers ports by position, so `port_number` must equal its block's position on 3.x (the apply fails before anything is sent when it does not), and a `udp` port is stored as `lport`/`rhost`/`rport`; `interface = "udp:<lport>:<rhost>:<rport>"` is converted both ways.
- **A `gns3_template` read that gets HTTP 500 names the template** and says it may have been changed outside Terraform (a 3.x server answers 500 for a template whose `compute_id` was set to an unknown compute).
- **Pre-push hook:** a push to `main` runs the scenarios with `-Dev` (a build of this checkout) when `VERSION` is ahead of the newest `v*` tag, because that release is not on the Registry yet, and against the published provider otherwise. It prints which mode it chose and why. A tag push is unchanged. The version comparison is `.githooks/lib-version.sh`, tested by `internal/githooks`.
- Build: `TestAccV3` also runs the image, ethernet switch and cloud acceptance tests; `TestAccV3NotPorted` is now `gns3_nat`, `gns3_qemu` and the `gns3_compute` data source only. 39 new fixtures under `pkg/gns3/testdata/v3/` (`images/*`, `nodes/switch_*`, `nodes/cloud_*`).
- Docs: `docs/api-drift-v3.md` records the image type detection, the absolute-path reads and the two-folder 500 and 400, the typed node probes, and the differences a user sees between a 2.2 and a 3.x server for the same image; `docs/api-v3-map.md` is updated.
- **GNS3 3.x: `gns3_drawing` and the `gns3_snapshot` action now work.** Both ran against GNS3 3.0.6 (`TestAccV3`: `TestAccDrawing*`, `TestAccSnapshot*`). Snapshots are looked up by name each time, so 3.x's habit of issuing new snapshot ids whenever a project is loaded does not affect them; a snapshot create while a node is started is refused by the 3.x server (409 `Project must be stopped in order to export it`) and the error says so. Still not on 3.x: `gns3_ethernet_switch`, `gns3_nat`, `gns3_cloud`, `gns3_qemu`, `gns3_image`, and the data sources `gns3_image` and `gns3_compute`.
- **GNS3 3.x: a 401 logs in again.** With `username` and `password` set, a request that answers 401 (the token expired, or the server restarted with a new key) makes the provider log in once more and repeat that request once. A `token` alone is never refreshed. A file upload is not repeated.
- GNS3 3.x errors that come as `{"detail": ...}` (an unknown route or a wrong method) now show the detail text as the message.
- Build: `Invoke-Build RecordFixture -FormBody <urlencoded>` records a form-encoded request (new fixtures `auth/login_form`, `auth/login_form_wrong_401`). `TestAccV3` also runs the drawing and snapshot acceptance tests.
- Docs: `docs/api-drift-v3.md` records the compute capabilities (read with the compute credentials, which the server generates at random on each start unless set), and that `node_types` lists `docker`, `iou` and `qemu` where none can be created. `README.md` and `CLAUDE.md` list `docs/api-drift-v3.md` among the hand-written pages.
- Build: `Invoke-Build Gns3V3Status` prints the `tf-gns3-v3` container state, the port, what `GET /v3/version` answers and whether `admin` / `admin` logs in. It changes nothing.
- Build: `Invoke-Build Gns3V3Start -Consoles` also publishes the console ports 5000-5100 on 127.0.0.1 (off by default: they clash with a running 2.2 server). `Gns3V3Start`, `Gns3V3Stop` and `Gns3V3Status` check docker first and fail with a clear message when it is missing or its daemon is not running; `Invoke-Build Preflight -V3` does the same check and prints the docker version.
- Build: `Invoke-Build RecordFixture -V3` records from the 3.x container: a `/v3/` path, a login as `admin` / `admin` with the bearer token sent, and the fixture written to `pkg/gns3/testdata/v3/<Name>.json` (the 2.2 fixtures are untouched). `-NoAuth` sends no token and `-Token <t>` sends that one, to record the 401s. A login answer's `access_token` is written as `<redacted>`. A new v3 fixture without `-Source` takes the server's OpenAPI document as its `_source`.
- Docs: `docs/api-drift-v3.md` records what GNS3 3.0.6 answered, call by call, against what the v2 client does, with a "v2 client method -> v3 status" table. 196 fixtures under `pkg/gns3/testdata/v3/`. Findings include: `snapshot_id` values change every time a project is loaded, snapshot create is refused while a node is started, a template `PUT` can change `template_type` and a `PUT` with an unknown `compute_id` leaves the template unreadable (500), an image upload under an existing name is a 500, and single node start needs a JSON body.
- Probe skill: the v3 steps (start the container, token, array trap).

## 0.4.0 - 2026-12-12

One behaviour change (closed projects are opened by default; see the Breaking line below, and how to turn it off), then additions: planning with no server, partial GNS3 3.x support, typed node resources, packet capture, snapshot delete, drawings and `private_config`.

### Closed projects

- **Breaking: a `terraform plan` (or apply or destroy) that used to fail on a closed project now opens it by default.** New provider argument `open_closed_projects` (Boolean, default `true`). GNS3 2.2.61 refuses every call on a node or link of a closed project (HTTP 403 `The project is not opened`), so a refresh of `gns3_node` or `gns3_link` failed. Now `gns3_node` and `gns3_link` read, update and delete, and the `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes`, `gns3_reload_nodes` and `gns3_snapshot` actions, open the closed project first. It is opened once per project even when many nodes refresh in parallel, and each project opened adds one warning to the output. **To keep the old behaviour (fail and leave the project closed), set `open_closed_projects = false` in the `provider "gns3"` block.**
- A project with `auto_start = true` is never opened this way, because opening it starts all of its nodes: it still fails, and the error now says why it was not opened and the two ways out (open it yourself, or set `auto_start = false`). `gns3_project` never opens anything; its `status` still reports what the server says.
- Known limit: `terraform destroy` on a closed project with `auto_start = true` stops with that error, because deleting its nodes needs the project open. Set `auto_start = false` first and apply it to the project alone (`terraform apply -target=gns3_project.<name>`; GNS3 accepts the change on a closed project, so nothing is opened), then destroy. A plain apply refreshes the nodes first and fails the same way.
- Snapshot create, restore and delete on a closed project also answer 403 on 2.2.61 (probed, in `docs/api-drift.md`); the actions open the project first.
- The `gns3_node` list resource description said the project must be open; GNS3 2.2.61 lists a closed project's nodes too (without `status`), and the list never opens a project.
- Advice to set `auto_open = true` as the workaround for a closed project is gone from the README and the error text.
- Probed on 2.2.61 and recorded in `docs/api-drift.md` ("Closed projects (2.2.61)"): single-node and single-link calls on a closed project answer 403, not 404 or 409; `POST .../open` is idempotent and safe to send concurrently; opening an `auto_start = true` project starts its nodes.
- New scenarios `closed-project-refresh` and `closed-project-destroy` (`minVersion` 0.4.0).

### Typed node resources

- **New typed node resources: `gns3_ethernet_switch`, `gns3_nat`, `gns3_cloud` and `gns3_qemu`.** Each has the common node attributes of `gns3_node` (same names and meaning) plus real attributes for its type, validated at plan time; no `properties` JSON, no `template_id`, no `startup_config`. `gns3_node` is unchanged and stays the catch-all (its code now shares one core with the typed resources). Import checks the node type and names the right resource when it is wrong; `gns3_link` accepts their `node_id` and `ports`. Docker, iou and vpcs are not typed yet.
- `gns3_ethernet_switch` ports are `port` blocks addressed by position: GNS3 2.2.61 resets a port's name and number to `Ethernet<N>` and `N` whenever the ports change, so `name` and `port_number` are read-only (probed; `docs/api-drift.md`, "Typed node resources (2.2.61)").
- **`gns3_nat` has run against a live server once, but only its API calls.** The GNS3 server binds a NAT node to an interface of its own host (`default_nat_interface` in the server config: `vmnet8` on Windows and macOS, `virbr0` on Linux; read from the server source at v2.2.61, in `docs/api-drift.md`), chosen by the server and not settable per node. On a host without it, create fails with HTTP 409 `NAT interface vmnet8 is missing`. On 2026-12-04, against GNS3 2.2.61 on Windows with the server config naming an existing host adapter, `TestAccNatResource` (create, update, import, destroy) and the `typed-nat` scenario (a link to a switch) passed. That proves the provider's calls; **it does not prove that traffic is NATed**, and the VMware `vmnet8` and Linux `virbr0` cases have not been seen. Manual-check-list item 1.14 is still not confirmed by its own block.
- New scenarios `typed-switch-lab` (two VPCS nodes through a switch with an access VLAN) and `typed-nat` (`minVersion` 0.4.0).

### Capture, snapshot delete, drawings and private_config

- **New actions `gns3_start_capture` and `gns3_stop_capture`** (Terraform 1.14+): packet capture on a `gns3_link` (`project_id`, `link_id`, and for start an optional `capture_file_name` and a `data_link_type` checked against the five values GNS3 documents). **A device on the link must be running**: GNS3 answers 409 `Cannot capture because there is no running device on this link` while both ends are stopped. The start action passes that error through with one added line telling you to run `gns3_start_nodes` first; it never starts nodes itself. `gns3_stop_capture` is idempotent, as the server is. Both open a closed project first (`open_closed_projects`). Probed on 2.2.61 (`docs/api-drift.md`, "Packet capture, drawings and the dynamips private config (2.2.61)").
- **`gns3_link` has four read-only attributes: `capturing`, `capture_file_name`, `capture_file_path` and `capture_compute_id`.** They never produce a diff: after an apply the plan is empty whether or not a capture runs, a capture started or stopped outside Terraform is read into state on refresh, and an unrelated link update plans them with their current values rather than "known after apply". `capture_file_path` is a path on the machine the GNS3 server runs on; GNS3 keeps the file name and path after a stop.
- **`gns3_snapshot` has `delete`** (Boolean, default false, refused at plan time together with `restore = true`): deletes the one snapshot called `name`, and fails when there is none or more than one.
- **New resource `gns3_drawing`**: an SVG shape or label on the canvas (`project_id`, `svg`, `x`, `y`, `z`, `rotation`, `locked`; the server's defaults apply to what is unset), with identity `{project_id, drawing_id}` and import by `<project_id>/<drawing_id>` or by identity. Destroying a locked drawing unlocks it first, because GNS3 refuses to delete a locked drawing. An `svg` that is not SVG is refused at plan time (the first element must be `svg`; a value unknown until apply is not checked), because GNS3 would replace it with `<svg></svg>` and the resource could never plan clean. It goes through the closed-project helper like `gns3_node` and `gns3_link`.
- **`gns3_node` has `private_config`** for `dynamips` routers, a sensitive string written like `startup_config` to `configs/i<dynamips_id>_private-config.cfg` in the node directory (read back on refresh; changes apply in place and take effect at the next start). It is refused at plan time on every other node type; `properties.private_config_content` is still refused, and its error now points at `private_config`. Whether Dynamips loads the file at the next start was not checked (it needs a real IOS image). It stays sensitive because a private config holds keys; its description now says so, and that `startup_config` is not sensitive.
- **Fix: renaming a dynamips `gns3_node` that has `startup_config` or `private_config` no longer leaves a non-empty plan.** GNS3 2.2.61 rewrites a dynamips router's config files when the router is renamed: the `hostname` line of the startup config, and the line ends of both files (seen in the acceptance test: the private file came back with CRLF). The update now writes the configured `startup_config` and `private_config` again after the rename, in the same apply (`docs/api-drift.md`, "Dynamips rename rewrites the startup and private config"). A dynamips create also needs `properties.ram`.
- `pkg/gns3`: `Client` gains `DrawingsAPI`; `LinksAPI` gains `StartCapture` and `StopCapture` and `Link` the four capture fields. New fixtures `links/start_capture*`, `links/get_capturing`, `links/stop_capture`, `drawings/*` and `nodes/file_*_private*`, recorded from 2.2.61.
- Docs: `docs/api-drift.md` cites the real capture docs pages (the guessed URL was a 404) and corrects the stream route (`.../pcap`). It also records, from the GNS3 server source at v2.2.61, how the NAT node picks its interface.
- New scenarios `capture-on-link` and `drawing-basic` (`minVersion` 0.4.0); manual-check-list items 1.15 (capture) and 1.16 (drawings).

### Planning works with no server

- **`terraform validate` and `terraform plan` no longer fail when the GNS3 server does not answer.** The configure step used to stop with "Cannot reach the GNS3 server" (for example when the server is created in the same apply). A server that does not answer is now one warning that names the address and where each part of it came from (argument, environment variable or default). It is never an error.
- An unknown provider argument (`host`, `port`, `scheme`, `username`, `password`, `token`, `insecure_skip_verify`) is no longer an error either. While one is unknown the provider does not contact the server; an operation that needs the server then fails with a message that names the unknown argument and the request.
- Building the client makes no network call. The server version is checked once, before the first request that needs the server, and a failure says what was being attempted (`cannot reach the GNS3 server at <address> while attempting POST /v2/projects`). A failed check is retried by the next operation, so a server that comes up during the apply works.
- A server that answers with a version other than 2.2.x or 3.x still works; the "untested version" notice is now written to the provider log at the first operation instead of shown as a diagnostic at configure (a diagnostic can only be raised by the call that holds the response).
- **Planning a create no longer calls the server.** The one plan-time call was in `gns3_node`: with `template_id` and `startup_config` or `private_config` set, `ModifyPlan` read the template to check the node type. That check now runs in Create (the same check already ran there). A `startup_config` on a template whose type has none is therefore refused at apply, not plan. Every other validator and plan modifier already worked from the configuration and state only.
- New: `Invoke-Build TestAccLateStart` runs the acceptance test `TestAccPlanBeforeServerExists` (plan with nothing listening, start a server on port 3180, apply creates a project).

### GNS3 3.x (v3 API), partial

- **The provider now speaks the GNS3 3.x v3 API for projects, templates, nodes, links and the node actions.** It asks the server on first use: `GET /v2/version`, then `GET /v3/version` when that answers 404. One `gns3.Client` interface has a v2 and a v3 implementation behind it; no resource checks the version. Tested against GNS3 3.0.6.
- **The `token` argument is no longer ignored.** On a 3.x server it is sent as the bearer token; with no token, `username` and `password` are exchanged for one with `POST /v3/access/users/login` on the first request. It is not refreshed: 3.0.6 tokens last 24 hours (`jwt_access_token_expire_minutes`, default 1440, read from the server), so one outlives any normal run; an expired token is a `401 Could not validate credentials` error and the next Terraform command logs in again. The "GNS3 token ignored" warning is gone; a 2.2.x server ignores `token` silently.
- Works on 3.x: resources `gns3_project`, `gns3_template`, `gns3_node`, `gns3_link` (with capture); data sources `gns3_project`, `gns3_template`, `gns3_version`; list resources `gns3_project`, `gns3_node`, `gns3_template`; actions `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes`, `gns3_reload_nodes`, `gns3_start_capture`, `gns3_stop_capture`; the closed-project opener. **Not ported:** `gns3_ethernet_switch`, `gns3_nat`, `gns3_cloud`, `gns3_qemu`, `gns3_drawing`, `gns3_image` and its data source, the data source `gns3_compute`, the action `gns3_snapshot`. They fail on a 3.x server with an error that says so (`... is not supported on GNS3 3.x by this provider release`). The four typed node resources are refused explicitly on 3.x, because 3.0.6 would accept the create but the resources model 2.2 behaviour (an apply failed with "inconsistent result"). New acceptance test `TestAccV3NotPorted` applies every not-ported type against 3.0.6 and checks for that error.
- New `docs/api-v3-map.md`: every v2 call the provider makes against its v3 equivalent (52 rows: 36 same, 11 changed, 2 removed, 3 new), taken from the 3.0.6 server's OpenAPI document.
- v3 differences the client absorbs: node start and stop answer 204 (the node is read back); a node created from a template ignores the requested `name` (renamed afterwards, safe against parallel creates swapping names); a template key its type lacks is silently dropped (reported as the refusal 2.2.61 gives, so the trial create still works); capture start and stop moved to `.../capture/start` and `.../capture/stop`.
- New: `Invoke-Build Gns3V3Start`, `Gns3V3Stop` and `TestAccV3` (a Linux container `tf-gns3-v3` on port 3181, because the 3.x server does not run on Windows; `test/gns3-v3/Dockerfile`; see `docs/gns3-install.md`).
- Test changes: the acceptance tests take the default template symbol, the built-in VPCS template id and the version data source's answer from the server under test, because those differ between 2.2.61 and 3.0.6.

### Build and test tooling

- `Invoke-Build Gns3Start -NatInterface <adapter name>` (also honoured by `TestAcc -AutoStart` and `Gns3Range`) writes `default_nat_interface` (lower case: the server matches it against lower-cased adapter names) into the server config the task generates, so a NAT node can be created. It changes nothing on the host.
- `scenario.json` `requires` accepts `nat`. `Invoke-Build Gns3Range` creates and deletes a nat node in a throwaway project and reports a scenario that requires it as `SKIP` with the server's answer when it cannot, in published and `-Dev` runs; a skip does not fail the run. `typed-nat` requires it.
- `Invoke-Build TestAcc -Run <regex>` passes a test filter to `go test`.
- `Invoke-Build RecordFixture` takes `-ExpectStatus <n>` and refuses to write a fixture when the server answers a different status (new fixtures `nodes/get_closed_403` and `links/get_closed_403`), `-BodyFile <path>` to send a file's bytes as the request body (`application/octet-stream`) and record them as the fixture's request text, for node-file writes (`-Body` is still for JSON), and `-Notes <text>` to write the fixture's `_notes` at record time. The `tf-provider-testing` and `probe` skills describe all three.
- New tests `TestNodeStartupConfigDynamipsRename` (fake server, which now rewrites a renamed dynamips router's startup file like 2.2.61) and `TestAccNodeStartupConfigDynamipsRename`.

## 0.3.1 - 2026-12-04

Docs and build changes only; no provider behaviour change.

- Docs: README corrected for 0.3.0 (Terraform version matrix, actions, list resources and functions in the table, an `action_trigger` example, start/stop and snapshot notes, "Not here yet" and dev-loop wording); the provider description now mentions actions, list resources and functions with the Terraform version each needs, and `examples/provider/provider.tf` pins `~> 0.3`.
- Build: new `Invoke-Build GoreleaserCheck` task runs `goreleaser check` on `.goreleaser.yml` at a pinned version (v2.13.3, `$GoreleaserVersion` in `.build.ps1`); `Release` runs it after `Test` and before `Gns3Range -Dev`.
- Build: new `Invoke-Build RegistryCheck -Version X.Y.Z [-TimeoutMinutes 15]` task polls `https://registry.terraform.io/v1/providers/JerryBalmer1/gns3` every 30 seconds, printing each poll, until `.version` equals `-Version`, and fails on timeout. Run it after pushing a release tag and before pushing `main`.
- Build: `.build.ps1` starts with `#Requires -Version 7`, so the Invoke-Build tasks fail early under Windows PowerShell 5.1; the README says they need PowerShell 7 (pwsh).

## 0.3.0 - 2026-11-04

Actions, list resources, resource identity and provider functions. Existing configurations keep working on older Terraform; only the new kinds need a newer one (actions and list resources: Terraform 1.14+; identity: 1.12+; functions: 1.8+).

New actions (Terraform 1.14+, run from `lifecycle { action_trigger { ... } }` or `terraform apply -invoke=action.<type>.<name>`):

- `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes`, `gns3_reload_nodes`: `project_id` (required) and `node_ids` (optional set). With no `node_ids` the action makes one project-wide call (`POST /v2/projects/{id}/nodes/{start|stop|suspend|reload}`); otherwise it calls each node in sorted order.
- `gns3_snapshot`: `project_id`, `name` and `restore` (default `false`). `false` creates a snapshot named `name` (GNS3 refuses a duplicate name with 409); `true` restores the one snapshot with that name and fails when there is none or more than one. On GNS3 2.2.61 a restore leaves every node stopped.
- On GNS3 2.2.61, VPCS has no suspend: `gns3_suspend_nodes` succeeds and VPCS nodes keep running. The action re-reads each targeted node after the call and warns for every node whose status did not change ("suspend had no effect on PC1 (vpcs); ..."); nodes that were already suspended are not warned about. On a closed project the project-wide calls fail with 403 "The project is not opened". Details in `docs/api-drift.md` ("Node actions and snapshots (2.2.61)").

New list resources (Terraform 1.14+, `terraform query`):

- `gns3_project` (no arguments), `gns3_node` (`project_id` required) and `gns3_template` (optional `template_type` filter; built-in templates are left out unless `include_builtin = true`, because `gns3_template` can't manage or import them). Each result carries the resource identity and, with `include_resource = true`, the full resource.

Resource identity (Terraform 1.12+):

- `gns3_project` {`project_id`}, `gns3_node` {`project_id`, `node_id`}, `gns3_link` {`project_id`, `link_id`}, `gns3_template` {`template_id`} and `gns3_image` {`compute_id`, `emulator`, `filename`}. Import works with an `import` block's `identity` and still with the existing ID strings. State written by 0.2.0 gains its identity on the next refresh, and the plan stays empty (`TestAccIdentityUpgradeFrom020`).

New provider functions:

- `provider::gns3::console_address(host, console)` returns `host:port` (IPv6 hosts in brackets); `provider::gns3::node_name(prefix, index)` returns `prefix-01` (index zero-padded to two digits).

`pkg/gns3`:

- `NodesAPI` gains `ReloadNode`, `SuspendNode`, `StartAllNodes`, `StopAllNodes`, `SuspendAllNodes` and `ReloadAllNodes`. New `SnapshotsAPI` (`ListSnapshots`, `CreateSnapshot`, `RestoreSnapshot`, `DeleteSnapshot`, type `Snapshot`), embedded in `Client`. Their fixtures are recorded from GNS3 2.2.61, including the 409 on a duplicate snapshot name and the 403 on a closed project.
- **Breaking** (`pkg/gns3` only, not the provider): code outside this module that implements `NodesAPI` or `Client` must add the new methods.

Tests, docs and build:

- New scenarios `actions-start-stop` (an `after_create` trigger starts two linked VPCS nodes, then `checks.ps1` runs `terraform apply -invoke` on `gns3_stop_nodes`) and `query-adopt` (`terraform query` finds the applied project). Both set `minVersion` 0.3.0.
- New examples under `examples/actions/`, `examples/list-resources/` (`list-resource.tfquery.hcl`) and `examples/functions/`, plus `import-by-identity.tf` for each resource; tfplugindocs generates `docs/actions/`, `docs/list-resources/` and `docs/functions/`.
- `.build.ps1`: terraform is found through `$env:TERRAFORM_EXE`, then the default Windows install path, then `PATH`, and Test, TestAcc, Docs, Checklist and Gns3Range all use it. New `Preflight` task prints the go, terraform, framework and plugin-testing versions and fails below Terraform 1.14. `Test-Docs` also exempts the generated `docs/actions/`, `docs/list-resources/`, `docs/functions/` and `docs/ephemeral-resources/` pages from the `Up:` rule.
- `Gns3Range -Quiet` prints only the summary table and failing steps; each scenario's terraform and `checks.ps1` output goes to `$env:TEMP\gns3\range-logs\<scenario>.log`, and a failure prints the last 40 lines of it.
- New `RecordFixture` task (`-Name <area>/<name> -Method -Path [-Body] [-Source]`): makes one call to the server `Gns3Start` started and writes it to `pkg/gns3/testdata/` with `_header`, `_source` and the live response.
- CI runs the tests against Terraform 1.14.x and the latest release. The check is now named `test (terraform 1.14.x)` / `test (terraform latest)`.
- New acceptance test `TestAccIdentityUpgradeFrom020` downloads the published 0.2.0 provider from the Registry, applies with it, then plans with this checkout and requires an empty plan.

New resource `gns3_template`:

- Manages a user template: `name`, `template_type`, `compute_id` (default `local`) and `properties`, a JSON object of type-specific fields (`ram`, `adapters`, `hda_disk_image`, ...) where only the keys you set are compared with the server. `template_id`, `builtin`, `category`, `symbol` and `default_name_format` are read from the server. Import by `template_id`.
- `gns3_node.template_id` can reference `gns3_template.<name>.template_id`.
- `name` and `properties` change in place. `template_type` and `compute_id` force a new template, because GNS3 2.2 ignores them in an update. GNS3 2.2 does not check type-specific keys in an update either, so a `properties` change is first tried on a throwaway template (`tf-validate-<random>`, deleted straight away) and refused if GNS3 rejects it.
- At plan time, `dynamips` needs `properties.platform` and `properties.image`, `docker` needs `properties.image`, and common fields in `properties` are refused. Built-in templates can't be imported or managed.
- What GNS3 2.2.61 does on template create, update and delete is in `docs/api-drift.md` ("Template create, update and delete (2.2.61)").
- `pkg/gns3`: `TemplatesAPI` gains `CreateTemplate`, `UpdateTemplate` and `DeleteTemplate`, and `Template.Properties` holds the type-specific keys.
- **Breaking** (`pkg/gns3` only, not the provider): `gns3.Template` has a new map field, `Properties`, so Go code that compares two `Template` values with `==` or uses one as a map key no longer compiles. Code outside this module that implements `TemplatesAPI` must add the three new methods.

Lab template and tests:

- New `lab-template/`: a root module to copy for your own lab (project, a `gns3_template`, two nodes with startup configs from `configs/`, one link), with a README. `Test-Docs` now requires `Up:` lines under `lab-template/` too.
- New scenario `template-roundtrip`: a vpcs `gns3_template` and one node created from it. It sets `minVersion` 0.3.0, so published runs skip it until the pins are bumped.
- `scenario.json` takes an optional `minVersion`. A published `Gns3Range` skips a scenario whose `main.tf` pins a lower provider version (`SKIP`, "requires provider >= X, pinned Y"); a skip does not fail the run. `-Dev` ignores it. The summary line counts skipped scenarios.
- New example `examples/resources/gns3_template`, applied by `TestExamples` and `TestAccExamples`.

`gns3_node`:

- The qemu `startup_config` error now explains that GNS3 2.2 config disks don't work on Windows and points to Ansible or cloud-init.

Agent and contributor tooling:

- Skills under `.claude/skills/`: `build-and-verify`, `release-prep`, `docs` and `report-template` (generic, for any Invoke-Build repo), plus `probe` and `add-scenario` (this repo).
- `.claude/settings.json`: a PreToolUse hook (`.claude/hooks/block-git-write.ps1`) blocks agent shell commands that run `git commit`, `git push` or `git tag`. `git tag -l` and `git tag --list` are allowed.
- `.githooks/pre-push` runs the build before a push: `Invoke-Build Release` when a tag is pushed, `Lint`, `Test` and `Gns3Range` for `main`, and `Lint` and `Test` for any other branch. A failing task blocks the push.
- pre-commit hook runs only this repository's vet and tests
- `CLAUDE.md` gains generic working rules: when to stop and ask, edit and stage only, the report template, and reporting tooling gaps.

Build (`.build.ps1`):

- New `Setup` task: sets `core.hooksPath=.githooks` and `hooks.rangeTask=Gns3Range` in this clone's git config.
- New `Test-Docs` task, also run in CI after the docs step. It fails on any relative link or image in a `.md` that does not resolve, and on any page under `docs/` or `test/scenarios/` without an `Up:` line. The generated Registry pages are exempt from the `Up:` rule.
- New `Release` task: `Lint`, `Test`, `Gns3Range -Dev` and `Test-Docs`, then a check that `docs/screenshots` has no uncommitted changes.
- `Gns3Range` runs `terraform init -upgrade`. It fails a scenario without applying or destroying when its state still holds resources from an earlier run.
- New `Gns3Range -Dev`: runs the scenarios with a `go build` of the checkout through a `dev_overrides` CLI config of its own, skips the lock-file version check and prints `DEV BUILD` in the summary.
- New `Gns3Range -Capture`: a stub that prints "capture not implemented". `docs/screenshots/` is tracked for it.
- New `Gns3Range -Scenario <name> -Inspect`: applies and checks one scenario, skips destroy, starts its nodes (`POST /v2/projects/{project_id}/nodes/start`), opens the project in gns3.exe unless one is already running (otherwise it prints where to open it, including the web UI address), leaves the server running and prints a numbered "what to do now" block with a `telnet://host:port` line per node, the scenario's expected commands and results, and the teardown command.
- New `Gns3Range -Scenario <name> -Destroy`: destroys a scenario left up by `-Inspect`, removes its state files and stops the server only if that `-Inspect` run started it. The stale-state refusal now names this command.
- The `Gns3Range` summary table has an `Action` column (`run`, `inspect`, `destroy`).
- `scenario.json` takes an optional `inspect` array (`node`, `command`, `expect`), printed by `-Inspect`. `vpcs-startup-config` has two: PC1 `show ip` and PC1 `ping 10.0.0.2`.
- The script now loads on Linux (CI): the GNS3 install folder is only resolved on Windows, and the GNS3 server tasks fail there with "GNS3 server tasks run on Windows only".

Docs:

- Hand-written pages under `docs/` and each scenario README have `Up:` and `See also:` lines. `test/scenarios/README.md` lists the scenarios.
- `templates/` holds the tfplugindocs default templates, unchanged.
- New hand-written `docs/manual-steps.md`: each step of looking at a scenario in the GUI by hand, and whether `-Inspect` automates it, prints it or leaves it manual.

## 0.2.0 - 2026-10-15

`gns3_node`:

- New `startup_config` attribute: day-zero configuration as text, for example `file("${path.module}/startup.vpc")`. The provider writes it through the node files endpoint, to `startup.vpc` on `vpcs` nodes and to `configs/i<dynamips_id>_startup-config.cfg` on `dynamips` nodes, and reads it back so drift shows in the plan. A change is applied in place and takes effect at the node's next start. Setting it on `qemu` (the disk image holds the config), `iou` and `docker` (not supported yet) or any other node type is an error at plan time. On `vpcs` it cannot be combined with `properties.startup_script`.
- Breaking: `properties.startup_config_content` and `properties.private_config_content` are now refused on `dynamips` nodes. GNS3 2.2 accepts them at create, then fails every later update of the node with HTTP 400 (see `docs/api-drift.md`). Use `startup_config` instead.

Testing:

- Scenario tests under `test/scenarios/` (`project-only`, `two-nodes-one-link`, `image-upload`, `vpcs-startup-config`). Each one is a Terraform root that uses the published `JerryBalmer1/gns3` from the Registry (pinned to 0.2.0), plus a `checks.ps1` that checks the result through the GNS3 v2 API.
- `Invoke-Build Gns3Range [-Scenario <name>]` runs them against a live server (starting one when none answers). For each scenario it runs init, apply, output, the checks and destroy, prints a summary table and fails if any scenario failed. Destroy runs even when the checks fail.

## 0.1.0 - 2026-10-15

First release. Targets GNS3 server 2.2.x over the REST v2 API.

Resources:

- `gns3_project`
- `gns3_node`
- `gns3_link`
- `gns3_image`

Data sources:

- `gns3_template`
- `gns3_compute`
- `gns3_project`
- `gns3_version`
- `gns3_image`

The GNS3 REST client is a public Go package, `github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3`.

CI:

- GitHub Actions moved to current majors (checkout v7, setup-go v7, setup-terraform v4, goreleaser-action v7, ghaction-import-gpg v7) and pinned to commit SHAs with a version comment.
- Runner image pinned to `ubuntu-24.04`.
- Dependabot updates actions and Go modules weekly, with minor and patch updates grouped.

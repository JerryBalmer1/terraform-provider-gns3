<p align="center"><img src="https://capsule-render.vercel.app/api?type=waving&color=0:2E3440,100:5E81AC&height=160&section=header&text=terraform-provider-gns3&fontSize=40&fontColor=ECEFF4&animation=fadeIn&desc=Network%20labs%20as%20code&descAlignY=72&descSize=18" alt="terraform-provider-gns3" /></p>

<p align="center"><a href="https://registry.terraform.io/providers/JerryBalmer1/gns3/latest"><img src="https://img.shields.io/badge/dynamic/json?url=https://registry.terraform.io/v1/providers/JerryBalmer1/gns3&query=$.version&label=registry" alt="Terraform Registry version" /></a> <a href="https://github.com/JerryBalmer1/terraform-provider-gns3/actions/workflows/ci.yml"><img src="https://github.com/JerryBalmer1/terraform-provider-gns3/actions/workflows/ci.yml/badge.svg" alt="CI" /></a> <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/JerryBalmer1/terraform-provider-gns3" alt="Go version" /></a> <a href="LICENSE"><img src="https://img.shields.io/github/license/JerryBalmer1/terraform-provider-gns3" alt="Licence" /></a></p>

# terraform-provider-gns3

A Terraform provider for [GNS3](https://www.gns3.com/): projects, nodes, links, templates and emulator images on a GNS3 server, managed through its REST API, plus actions, list resources and functions. Registry address `JerryBalmer1/gns3`, version 0.5.0.

## GNS3 version

Built against the **GNS3 server 2.2.52** controller API (REST v2, `/v2/...`), as documented at <https://gns3-server.readthedocs.io/en/stable/endpoints.html>. (`docs.gns3.com/apiv2` returned 404 when this was written; the readthedocs pages are the same reference.) Each client method in `pkg/gns3/` cites its endpoint page.

It has been run against a live **GNS3 2.2.61** server on Windows (2026-10-07): every acceptance test passes, `manual-check-list.md` section 1 has been seen, and the client fixtures are recorded from that server. Where 2.2.61 differs from the 2.2.52 docs, [docs/api-drift.md](docs/api-drift.md) lists the difference and which one the client follows.

## Requirements

- Terraform: the resources and data sources work on older Terraform; provider functions need 1.8+, resource identity 1.12+, and actions and list resources 1.14+. CI tests 1.14.x and the latest release.
- Go 1.25.8+ to build (the floor set by terraform-plugin-framework 1.19 and terraform-plugin-testing 1.16)
- A GNS3 server 2.2.x reachable over HTTP(S)

## Get a server

For Windows with nothing installed. GNS3 is not on winget; the Windows build is the all-in-one installer attached to each release at <https://github.com/GNS3/gns3-gui/releases> (`GNS3-<version>-all-in-one.exe`, with a `.sha256` file beside it). It installs the GUI, the server and extras (Npcap, Wireshark, Dynamips, QEMU, Solar-PuTTY, ...); the provider needs only the server and VPCS.

With [Invoke-Build](https://github.com/nightroman/Invoke-Build) (`Install-Module InvokeBuild -Scope CurrentUser`), from the repo root:

1. **Install:** `Invoke-Build Gns3Install` (latest release; `-Version 2.2.61` for a specific one). It downloads the installer and its `.sha256` to `$env:TEMP\gns3`, refuses on a hash mismatch, runs the installer silently (accept the UAC prompt) and records the result in `docs/gns3-install.md`.
2. **Start:** `Invoke-Build Gns3Start`. It runs `gns3server.exe` in the background on `127.0.0.1:3080` with its own config under `$env:TEMP\gns3\config`, so your GUI settings and projects are untouched. `Invoke-Build Gns3Stop` stops it again (only that server, never one started from the GUI).
3. **Verify:** `Invoke-Build Gns3Status` prints the installed version, the server process and port, and what `GET /v2/version` answers.

The install is recorded in [docs/gns3-install.md](docs/gns3-install.md). For emulator images (where each compute keeps them, free images for a lab, licensing, and a worked `gns3_image` example) see [docs/images.md](docs/images.md); `Invoke-Build Gns3Images` lists the images a compute has.

`Invoke-Build TestAcc -AutoStart` does steps 2 and 3 itself, runs the acceptance tests, and stops the server afterwards if it started it.

Without Invoke-Build, the same three steps by hand in PowerShell:

1. **Install:**

   ```powershell
   $v = '2.2.61'
   $base = "https://github.com/GNS3/gns3-gui/releases/download/v$v/GNS3-$v-all-in-one.exe"
   $dir = New-Item -ItemType Directory -Force (Join-Path $env:TEMP 'gns3')
   Invoke-WebRequest "$base.sha256" -OutFile "$dir\installer.sha256"
   Invoke-WebRequest $base -OutFile "$dir\GNS3-$v-all-in-one.exe"
   $want = ((Get-Content "$dir\installer.sha256" -Raw).Trim() -split '\s+')[0]
   if ((Get-FileHash "$dir\GNS3-$v-all-in-one.exe").Hash -ne $want) { throw 'SHA-256 mismatch' }
   Start-Process "$dir\GNS3-$v-all-in-one.exe" -ArgumentList '/S' -Verb RunAs -Wait
   ```

2. **Start:** start GNS3 from the Start menu and finish (or skip) its setup wizard; the GUI runs its own local server on `127.0.0.1:3080` while it is open. To run the server without the GUI, write a config like the one `Gns3Start` writes (`[Server]` host, port and paths, `[VPCS] vpcs_path = C:\Program Files\GNS3\vpcs\vpcs.exe`, `[Dynamips] dynamips_path = C:\Program Files\GNS3\dynamips\dynamips.exe`; Windows runs the built-in switch and hub on Dynamips) and run `& 'C:\Program Files\GNS3\gns3server.exe' --config <that file> --local`.
3. **Verify:** `Invoke-RestMethod http://127.0.0.1:3080/v2/version` prints `version` and `local`.

## Provider configuration

```terraform
provider "gns3" {
  host = "127.0.0.1" # GNS3_HOST
  port = 3080        # GNS3_PORT
}
```

| Argument | Environment | Default | Notes |
|---|---|---|---|
| `host` | `GNS3_HOST` | `127.0.0.1` | |
| `port` | `GNS3_PORT` | `3080` | |
| `scheme` | | `http` | `http` or `https` |
| `username` | `GNS3_USERNAME` | | HTTP Basic auth (`auth = True` in `gns3_server.conf`) |
| `password` | `GNS3_PASSWORD` | | Sensitive |
| `token` | `GNS3_TOKEN` | | Sensitive. Bearer token for a GNS3 3.x server (v3 API); with no token, `username` and `password` are used to log in. A 2.2.x server ignores it. A `token` alone is not refreshed; with `username` and `password` a 401 logs in again; see [GNS3 3.x](#gns3-3x) |
| `insecure_skip_verify` | | `false` | Skip TLS verification for `https` |
| `open_closed_projects` | | `true` | Open a closed project when a node, link or action needs it (see [Behaviour worth knowing](#behaviour-worth-knowing)) |

A value set in the provider block wins over its environment variable, and the environment variable wins over the default. Configuring the provider makes no network call. The server is asked which API it speaks (`GET /v2/version`, then `GET /v3/version`) before the first operation that needs it; `validate` and `plan` work with no server answering (one warning), and an operation that needs the server fails with the address and the error.

## Resources, data sources, actions, list resources and functions

| Type | Name | Docs |
|---|---|---|
| Resource | `gns3_project` | [docs/resources/project.md](docs/resources/project.md) |
| Resource | `gns3_node` | [docs/resources/node.md](docs/resources/node.md) |
| Resource | `gns3_ethernet_switch` | [docs/resources/ethernet_switch.md](docs/resources/ethernet_switch.md) |
| Resource | `gns3_nat` | [docs/resources/nat.md](docs/resources/nat.md) |
| Resource | `gns3_cloud` | [docs/resources/cloud.md](docs/resources/cloud.md) |
| Resource | `gns3_qemu` | [docs/resources/qemu.md](docs/resources/qemu.md) |
| Resource | `gns3_link` | [docs/resources/link.md](docs/resources/link.md) |
| Resource | `gns3_drawing` | [docs/resources/drawing.md](docs/resources/drawing.md) |
| Resource | `gns3_image` | [docs/resources/image.md](docs/resources/image.md) |
| Resource | `gns3_template` | [docs/resources/template.md](docs/resources/template.md) |
| Data source | `gns3_template` | [docs/data-sources/template.md](docs/data-sources/template.md) |
| Data source | `gns3_compute` | [docs/data-sources/compute.md](docs/data-sources/compute.md) |
| Data source | `gns3_project` | [docs/data-sources/project.md](docs/data-sources/project.md) |
| Data source | `gns3_version` | [docs/data-sources/version.md](docs/data-sources/version.md) |
| Data source | `gns3_image` | [docs/data-sources/image.md](docs/data-sources/image.md) |
| Action | `gns3_start_nodes` | [docs/actions/start_nodes.md](docs/actions/start_nodes.md) |
| Action | `gns3_stop_nodes` | [docs/actions/stop_nodes.md](docs/actions/stop_nodes.md) |
| Action | `gns3_suspend_nodes` | [docs/actions/suspend_nodes.md](docs/actions/suspend_nodes.md) |
| Action | `gns3_reload_nodes` | [docs/actions/reload_nodes.md](docs/actions/reload_nodes.md) |
| Action | `gns3_snapshot` | [docs/actions/snapshot.md](docs/actions/snapshot.md) |
| Action | `gns3_start_capture` | [docs/actions/start_capture.md](docs/actions/start_capture.md) |
| Action | `gns3_stop_capture` | [docs/actions/stop_capture.md](docs/actions/stop_capture.md) |
| List resource | `gns3_project` | [docs/list-resources/project.md](docs/list-resources/project.md) |
| List resource | `gns3_node` | [docs/list-resources/node.md](docs/list-resources/node.md) |
| List resource | `gns3_template` | [docs/list-resources/template.md](docs/list-resources/template.md) |
| Function | `console_address` | [docs/functions/console_address.md](docs/functions/console_address.md) |
| Function | `node_name` | [docs/functions/node_name.md](docs/functions/node_name.md) |

`gns3_node` is the generic node resource and mirrors GNS3's own API (one node endpoint, a node type, a free-form properties object), so every node type works, including ones with no dedicated schema. The cost is that `properties` is JSON and a wrong key is only rejected by the server at apply. `gns3_node` stays the catch-all. Four node types also have typed resources, with real attributes validated at plan time and no JSON: [`gns3_ethernet_switch`](docs/resources/ethernet_switch.md), [`gns3_nat`](docs/resources/nat.md), [`gns3_cloud`](docs/resources/cloud.md) and [`gns3_qemu`](docs/resources/qemu.md). Use a typed resource when it models what you need, and `gns3_node` for any other type or any setting a typed resource does not have. `gns3_nat` has been run against a live server once (GNS3 2.2.61 on Windows, 2026-12-04, with the server config naming an existing host adapter as `default_nat_interface`): its create, update, import, delete and link calls work. That does not show that traffic is NATed, and VMware's `vmnet8` and Linux's `virbr0` have not been seen. Creating a NAT node needs a compute with the interface the GNS3 server binds it to.

`docs/` is generated by tfplugindocs from the schema and `examples/`; never edit it by hand. Run `make docs`. The exceptions are six hand-written pages: [docs/api-drift.md](docs/api-drift.md), [docs/api-drift-v3.md](docs/api-drift-v3.md), [docs/api-v3-map.md](docs/api-v3-map.md), [docs/gns3-install.md](docs/gns3-install.md), [docs/images.md](docs/images.md) and [docs/manual-steps.md](docs/manual-steps.md).

A two-PC lab with a link between them, using only the built-in VPCS template:

```terraform
resource "gns3_project" "lab" {
  name = "lab"
}

data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc" {
  for_each        = { PC1 = -150, PC2 = 150 }
  project_id      = gns3_project.lab.project_id
  template_id     = data.gns3_template.vpcs.template_id
  name            = each.key
  x               = each.value
  start_on_create = true
}

resource "gns3_link" "pc1_pc2" {
  project_id = gns3_project.lab.project_id
  node {
    node_id        = gns3_node.pc["PC1"].node_id
    adapter_number = gns3_node.pc["PC1"].ports[0].adapter_number
    port_number    = gns3_node.pc["PC1"].ports[0].port_number
  }
  node {
    node_id        = gns3_node.pc["PC2"].node_id
    adapter_number = gns3_node.pc["PC2"].ports[0].adapter_number
    port_number    = gns3_node.pc["PC2"].ports[0].port_number
  }
}
```

Start the nodes after they are created, with an action (Terraform 1.14+). This is `examples/actions/gns3_start_nodes/action.tf` up to its second action; `start_on_create` is not needed:

```terraform
# Actions need Terraform 1.14 or later.
resource "gns3_project" "lab" {
  name = "tf-example-start-nodes"
}

data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc1" {
  project_id  = gns3_project.lab.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC1"

  # Start every node in the project once this node exists.
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.gns3_start_nodes.all]
    }
  }
}

# No node_ids: every node in the project.
action "gns3_start_nodes" "all" {
  config {
    project_id = gns3_project.lab.project_id
  }
}
```

Run an action on demand with `terraform apply -invoke=action.gns3_start_nodes.all`.

### Behaviour worth knowing

- Every API error is reported with the HTTP method, the endpoint, the HTTP status and the server's message, for example `GNS3 API POST /v2/projects/<id>/links returned HTTP 409: Cannot connect to itself`.
- `gns3_project` is created opened. Destroying it closes the project first and then deletes it from disk.
- A closed project hides its nodes and links from the API: GNS3 2.2.61 answers every call on them with 403 `The project is not opened`. By default (`open_closed_projects = true` on the provider) a read, update or delete of a `gns3_node` or `gns3_link`, and the node and snapshot actions, open the closed project first, once per project however many nodes are refreshed, and add one warning to the output naming the project. A project whose `auto_start` is `true` is never opened this way, because opening it starts all of its nodes and a plan must not boot a lab: that fails with an error that says to open the project yourself or set `auto_start = false`. With `open_closed_projects = false` nothing is opened and the refresh fails as before. `gns3_project` never opens anything; its `status` shows what the server reports. The `gns3_node` list resource lists a closed project's nodes too (2.2.61 answers 200, with no `status`) and never opens it. **Known limit:** `terraform destroy` on a closed project with `auto_start = true` stops with the new error, because deleting its nodes needs the project open. The way out is to set `auto_start = false` first and apply that to the project alone, which works without opening it (`terraform apply -target=gns3_project.<name>`; a plain apply refreshes the nodes first and fails the same way), then destroy.
- `gns3_node.properties` takes a JSON object. Only the keys you set are compared with the server, so emulator defaults you never set don't show up as drift.
- A VPCS node's `startup_script` is written to and read from its `startup.vpc` file, not sent as a property: GNS3 2.2 rejects it in node updates (see [docs/api-drift.md](docs/api-drift.md)).
- Destroying a project retries for up to 15 seconds while a Windows server reports "Cannot delete project directory … being used by another process", which happens when a just-deleted node's emulator has not exited yet.
- `start_on_create` covers the first start only. After that, the `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes` and `gns3_reload_nodes` actions (Terraform 1.14+) handle power state, run from a resource's `lifecycle { action_trigger { ... } }` block or with `terraform apply -invoke=action.<type>.<name>`.
- `gns3_snapshot` creates a snapshot called `name`, with `restore = true` restores the one snapshot with that name, or with `delete = true` deletes it (`restore` and `delete` cannot be combined; both fail when no snapshot or more than one has that name). On GNS3 2.2.61 a restore leaves every node stopped; start them again with `gns3_start_nodes`.
- `gns3_start_capture` and `gns3_stop_capture` (Terraform 1.14+) start and stop a packet capture on a `gns3_link`. **A device on the link must be running**: GNS3 answers 409 "Cannot capture because there is no running device on this link" while both ends are stopped, and the start action passes that error through with a line telling you to run `gns3_start_nodes` first; it never starts nodes itself. Stopping is idempotent. `gns3_link` reports `capturing`, `capture_file_name`, `capture_file_path` (a path on the GNS3 server's host) and `capture_compute_id` as read-only attributes that never show as a change, whether a capture is running or not.
- `gns3_drawing` manages an SVG shape or label on the canvas (`svg`, `x`, `y`, `z`, `rotation`, `locked`). `svg` must be SVG: GNS3 replaces anything else with `<svg></svg>`, so the provider refuses it at plan time. Destroying a locked drawing unlocks it first, because GNS3 will not delete a locked one.
- `private_config` on `gns3_node` (dynamips only, marked sensitive) is written to the router's `configs/i<dynamips_id>_private-config.cfg` like `startup_config` is to its startup file, and refused at plan time on every other node type. It is sensitive because it holds keys; `startup_config` is not sensitive. GNS3 2.2.61 rewrites a dynamips router's startup file when the router is renamed, so a rename writes `startup_config` and `private_config` again in the same apply and the plan stays empty.
- `ports` is read back from the server after create, so `gns3_link` can reference `gns3_node.x.ports[n]`.
- `gns3_image` uploads a qemu, iou or dynamips image from `source_url` or `source_path`, checking `md5sum` first when it is set. **On GNS3 2.2 destroying it leaves the file on the compute**: 2.2 has no API to delete images, so destroy only removes it from state and warns. **On GNS3 3.x destroy deletes the image**, and fails with the server's list of templates while one uses it. A file of the same name with different content is never overwritten at create. Docker images are not covered; GNS3 pulls them itself.
- `gns3_template` manages a user template; its type-specific fields go in `properties` as JSON. GNS3 2.2 does not check those in an update, so the provider tries a change on a throwaway template first. Built-in templates stay with the `gns3_template` data source. To start a lab of your own, copy [lab-template/](lab-template/README.md).

### GNS3 3.x

The provider speaks the v3 API of a GNS3 3.x server (tested on **3.0.6**, in a Linux container: `Invoke-Build Gns3V3Start`, `TestAccV3`) as well as the 2.2 v2 API; it asks the server which on first use. A 3.x server needs a login: set `token`, or `username` and `password` (the default account is `admin` / `admin`).

| | Types |
|---|---|
| **Work on 3.x** | Resources `gns3_project`, `gns3_template`, `gns3_node`, `gns3_ethernet_switch`, `gns3_cloud`, `gns3_link` (with capture), `gns3_drawing` and `gns3_image` (destroy deletes the image on 3.x); data sources `gns3_project`, `gns3_template`, `gns3_image` and `gns3_version`; list resources `gns3_project`, `gns3_node` and `gns3_template`; actions `gns3_start_nodes`, `gns3_stop_nodes`, `gns3_suspend_nodes`, `gns3_reload_nodes`, `gns3_start_capture`, `gns3_stop_capture` and `gns3_snapshot`; the provider functions |
| **Not ported** (fail on 3.x with "... is not supported on GNS3 3.x by this provider release") | Resources `gns3_nat` and `gns3_qemu` (the test server cannot create either); data source `gns3_compute` (the server cannot read its own local compute) |

`TestAccV3NotPorted` applies each not-ported type against 3.0.6 and checks for that error. What differs between the two APIs is in [docs/api-v3-map.md](docs/api-v3-map.md).

A `token` alone is never refreshed. With `username` and `password` set, a request answered 401 (the token expired, or the server restarted with a new key) makes the provider log in once more and repeat that request once; a file upload is not repeated. 3.0.6 issues tokens that last 24 hours (`jwt_access_token_expire_minutes`, default 1440), longer than a normal run, and every Terraform command starts a new provider process that logs in again. An expired `token`, or a server set to a shorter lifetime, shows `GNS3 API <method> <endpoint> returned HTTP 401: Could not validate credentials`.

## Local development loop

Build and install the provider into the Go bin directory:

```powershell
Set-Location C:\__Code\terraform-provider-gns3
go install .
```

Point Terraform at that directory with `dev_overrides`. On Windows the CLI config file is `%APPDATA%\terraform.rc`; on Linux and macOS it is `~/.terraformrc`. This PowerShell writes it, keeping a copy of any existing file as `terraform.rc.bak`:

```powershell
$bin = go env GOBIN
if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$rc = Join-Path $env:APPDATA 'terraform.rc'
if (Test-Path $rc) { Copy-Item $rc "$rc.bak" -Force }
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $rc -Encoding ascii
```

The equivalent `~/.terraformrc` on Linux or macOS:

```hcl
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "/home/<you>/go/bin"
  }
  direct {}
}
```

Then, in any directory whose configuration has `source = "JerryBalmer1/gns3"` (see `examples/provider/provider.tf`), run `terraform plan` or `terraform apply` directly. Terraform prints "Provider development overrides are in effect" and uses the local build. Rerun `go install .` after every change.

Under a dev override:

- **`terraform init` is not needed.** Under `dev_overrides` Terraform uses the local build directly. Running `init` still contacts the Registry for the published release, which is not the build under test.
- **`terraform providers mirror` ignores `dev_overrides`.** It always downloads the published release from the registry, never your local build. `terraform providers` and `terraform providers schema -json` do use the override.

To get the old behaviour back, delete the `dev_overrides` block (or restore `terraform.rc.bak`).

## Make targets

The Invoke-Build tasks need PowerShell 7 (pwsh). `GNUmakefile` has `build`, `install`, `test`, `testacc`, `docs`, `lint` and `fmt`, and stays the cross-platform path. On Windows, `.build.ps1` has the same commands as Invoke-Build tasks (`Build`, `Install`, `Test`, `Lint`, `Docs`; `Invoke-Build` alone runs `Build`, `Lint`, `Test`), plus `Gns3Status`, `Gns3Install`, `Gns3Start`, `Gns3Stop`, `Gns3Images`, `TestAcc [-AutoStart]` and `Checklist -Item <n.m>`, which runs one `manual-check-list.md` item in a fresh pwsh and prints its output beside its Expect line. `Test-Docs` checks that every relative link in the repo's `.md` files resolves and that every page under `docs/` and `test/scenarios/` has an `Up:` line, apart from the generated Registry pages (CI runs it too). `Gns3Range` runs the scenarios with the provider published on the Registry; `Gns3Range -Dev` runs them with a `go build` of this checkout through a `dev_overrides` CLI config of its own and prints `DEV BUILD` in its summary. `Release` runs `Lint`, `Test`, `Gns3Range -Dev` and `Test-Docs`, and checks that `docs/screenshots` has no uncommitted changes.

Inspect a scenario: `Invoke-Build Gns3Range -Scenario <name> -Inspect` applies it, starts its nodes, opens it in the GNS3 GUI and prints console links and the teardown command (`-Destroy`); see [test/scenarios/README.md](test/scenarios/README.md#inspect-a-scenario) and [docs/manual-steps.md](docs/manual-steps.md).

Run `Invoke-Build Setup` once per clone. It sets `git config core.hooksPath .githooks`, so `git push` runs [.githooks/pre-push](.githooks/pre-push) first: pushing a tag runs `Release`, pushing `main` runs `Lint`, `Test` and `Gns3Range`, and any other branch runs `Lint` and `Test`. A failing task blocks the push.

Without make or Invoke-Build, run the commands directly:

| Target | Command |
|---|---|
| `make build` | `go build -o . ./...` |
| `make install` | `go install .` |
| `make test` | `go test ./... -count=1 -timeout 10m` |
| `make testacc` | `$env:TF_ACC = '1'; go test ./internal/provider/ -run TestAcc -count=1 -v -timeout 60m` |
| `make docs` | `go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-name gns3`, then `... validate --provider-name gns3` |
| `make lint` | `go vet ./...`; `go run honnef.co/go/tools/cmd/staticcheck@v0.7.0 ./...` with `GOTOOLCHAIN=go1.25.8` set for that command (v0.7.0 can't read Go 1.27 export data); `gofmt -l .` (must print nothing) |

## Using the client without Terraform

The REST client the provider uses is a public Go package:

```go
import "github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3"
```

```go
c := gns3.NewV2(gns3.Config{Host: "127.0.0.1", Port: 3080})
v, err := c.GetVersion(context.Background())
if err != nil {
	log.Fatal(err)
}
fmt.Println(v.Version)
```

`NewV2` talks to GNS3 server 2.2.x over REST v2 (`/v2/...`), with HTTP Basic auth when `Config.Username` is set. Every non-2xx response comes back as `*gns3.APIError`. The package is versioned with the provider and follows semantic versioning: breaking changes to its exported API come only with a new major version. The package documentation (`go doc github.com/JerryBalmer1/terraform-provider-gns3/pkg/gns3`) lists every method.

## Tests

- **Client unit tests** (`pkg/gns3/*_test.go`): each client method is replayed against `httptest` from a fixture in `pkg/gns3/testdata/<area>/<name>.json`. The harness checks the method, the path and the JSON request body. Each fixture names its provenance in `_header` and its docs page in `_source`. Every fixture is recorded from a local Windows GNS3 2.2.61 server (2026-10-07; the image fixtures 2026-10-15) except `images/docker_list.json`, which is `hand-written from docs, not recorded` because a Windows compute has no Docker; `_notes` says how a recording was set up when that is not obvious. Node file fixtures carry `text` instead of `body` for their raw, non-JSON content.
- **Provider unit tests** (`internal/provider/*_test.go`, `Test*` without `Acc`): the same create, update, import, replace and destroy steps as the acceptance tests, run with `resource.UnitTest` against the in-memory fake in `fakeserver_test.go`. They drive the real Terraform CLI on `PATH`. The `TestExamples` test applies every `examples/resources/*/resource.tf` and requires an empty plan afterwards.
- **Acceptance tests** (`TestAcc*`, run only with `TF_ACC=1`): the same steps against the live server in `GNS3_HOST`/`GNS3_PORT`/... . They create projects named `tf-acc-*`, plus `tf-example-project`, `tf-example-node` and `tf-example-link` from the examples, and destroy them at the end. The image tests upload small generated files named `tf-acc-image*.img` to the qemu images folder; on 2.2 those stay there (GNS3 2.2 cannot delete images), on 3.x destroy deletes them. `Invoke-Build TestAcc -AutoStart` keeps them in its own `$env:TEMP\gns3\data\images`. `TestAccExamples` skips the `gns3_image` example (a 612 MiB download); the image tests cover it. `TestAccExamples` is the idempotency test: a fresh apply of each example must leave an empty plan.

## Not here yet

| Feature | Why |
|---|---|
| Typed resources for docker, iou and vpcs | `gns3_node` covers these types for now. Docker and IOU nodes need a Linux compute (GNS3 2.2 runs docker containers and IOU images only there), so they wait until one is available to probe and test against; vpcs is next. |
| GNS3 3.x for the rest of the types | 3.x (tested on 3.0.6) works for projects, templates, nodes, `gns3_ethernet_switch`, `gns3_cloud`, links, capture, drawings, snapshots, images and the node actions; see [docs/api-v3-map.md](docs/api-v3-map.md). Not ported: `gns3_nat` and `gns3_qemu` (a node of either type cannot be created in the test container: it has no `virbr0` interface and no QEMU) and the `gns3_compute` data source; each fails on 3.x with an error that says so. |
| Project export/import | These are file transfers (`/export`, `/import` stream a .gns3project archive), not resources. |
| `startup_config` on qemu, iou and docker | Only `vpcs` and `dynamips` nodes have it. GNS3 2.2 config disks for qemu do not work on Windows computes, and iou and docker have no probed startup file yet; configure those after boot with Ansible, or cloud-init where the image supports it. |

## Release

To release, update `CHANGELOG.md` (kept by hand), then push a tag `vX.Y.Z`. The `Release` workflow (`.github/workflows/release.yml`) imports the GPG key from the `GPG_PRIVATE_KEY` and `PASSPHRASE` repository secrets and runs GoReleaser (`.goreleaser.yml`). GoReleaser builds the Registry layout (a zip per OS/arch, `SHA256SUMS` and the manifest), signs the checksum file and publishes a GitHub release. The Terraform Registry picks up the new release from GitHub. The Registry needs the matching public key added to the namespace before the first release.

The `CI` workflow (`.github/workflows/ci.yml`) runs on pushes to `main` and on pull requests. It runs build, vet, gofmt, staticcheck, the unit tests and a check that `docs/` matches the tfplugindocs output. It does not run acceptance tests.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

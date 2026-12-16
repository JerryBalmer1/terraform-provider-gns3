# terraform-provider-gns3 manual check list

Provider version: 0.4.0
Built against: GNS3 server 2.2.52 docs (REST v2); live-checked against GNS3 server 2.2.61 on 2026-10-07 (see docs/api-drift.md)
Last updated: 2026-12-04

Append-only: never renumber items. New items go at the end of their section; a withdrawn item keeps its number with "(removed in 0.x.0)". Every block is self-contained. It installs the provider with `go install .` and writes its own dev-override CLI config under `$env:TEMP` through `TF_CLI_CONFIG_FILE`, so `%APPDATA%\terraform.rc` is never read or changed. An Expect marked "(not yet seen: needs a GNS3 server)" is what the code and docs predict; replace the marker once you have seen it.

## 0 Setup

### 0.1 Version and exported types

Builds the provider, prints its version, and lists the resource, data source, action, list resource and function types it exports. Actions and list resources need Terraform 1.14 or later; the block uses `TERRAFORM_EXE` when set, else `terraform` on PATH.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
& (Join-Path $bin 'terraform-provider-gns3.exe') -version
$d = Join-Path $env:TEMP 'gns3-check-0.1'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf $d
$tf = if ($env:TERRAFORM_EXE) { $env:TERRAFORM_EXE } else { 'terraform' }
Push-Location $d
$s = (& $tf providers schema -json | ConvertFrom-Json).provider_schemas.'registry.terraform.io/jerrybalmer1/gns3'
'resources:      ' + (($s.resource_schemas.PSObject.Properties.Name | Sort-Object) -join ', ')
'data sources:   ' + (($s.data_source_schemas.PSObject.Properties.Name | Sort-Object) -join ', ')
'actions:        ' + (($s.action_schemas.PSObject.Properties.Name | Sort-Object) -join ', ')
'list resources: ' + (($s.list_resource_schemas.PSObject.Properties.Name | Sort-Object) -join ', ')
'functions:      ' + (($s.functions.PSObject.Properties.Name | Sort-Object) -join ', ')
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: `0.4.0` (not yet seen: needs a build of 0.4.0), then `resources:      gns3_cloud, gns3_drawing, gns3_ethernet_switch, gns3_image, gns3_link, gns3_nat, gns3_node, gns3_project, gns3_qemu, gns3_template` (typed node resources and `gns3_drawing` added for 0.4.0; seen 2026-12-04 from a build of this checkout, with the actions below), `data sources:   gns3_compute, gns3_image, gns3_project, gns3_template, gns3_version`, `actions:        gns3_reload_nodes, gns3_snapshot, gns3_start_capture, gns3_start_nodes, gns3_stop_capture, gns3_stop_nodes, gns3_suspend_nodes` (`gns3_start_capture` and `gns3_stop_capture` added for 0.4.0), `list resources: gns3_node, gns3_project, gns3_template` and `functions:      console_address, node_name`. Seen 2026-11-04 for 0.3.0 (the same commands against a build in a scratch folder; no GNS3 server is needed). Actions, list resources and functions added for 0.3.0 on 2026-11-04. Earlier: resources and data sources seen 2026-10-16 (`gns3_template` added to the resources on 2026-10-16; `gns3_image` added in both lists and version bumped to 0.2.0 on 2026-10-15).

Tests: none (the schema listing is not asserted in Go; `TestExamples` loads every resource type)

## 1 Provider against a local GNS3 2.2 server

Every item in this section needs a GNS3 2.2.x server on `127.0.0.1:3080`, or `GNS3_HOST`/`GNS3_PORT` set. Items 1.2 to 1.5 create projects named `tf-example-*` and destroy them before they finish.

### 1.1 Build and resolve through the dev override

Builds the provider and confirms Terraform resolves `JerryBalmer1/gns3` to the local build without `terraform init`.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go build ./...
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.1'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf $d
Copy-Item .\examples\data-sources\gns3_version\data-source.tf $d
Push-Location $d
terraform providers
terraform plan
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: `go build` prints nothing. `terraform providers` lists `provider[registry.terraform.io/jerrybalmer1/gns3] ~> 0.1`. `terraform plan` warns "Provider development overrides are in effect" naming your Go bin directory, then shows `Changes to Outputs: + gns3_version = "2.2.<n>"` (seen 2026-10-07 against GNS3 2.2.61: `+ gns3_version = "2.2.61"`). With no server running, the plan instead fails with "Cannot reach the GNS3 server … GET /v2/version" (seen 2026-10-07 on Terraform 1.9.8). `terraform providers mirror` is left out on purpose: it ignores `dev_overrides`, always asks the registry, and fails with "Provider not available" until the provider is published (seen 2026-10-07 on Terraform 1.9.8).

Tests: "TestProviderUnreachableServer"

### 1.2 gns3_project apply and re-plan

Applies `examples/resources/gns3_project`, re-plans, and destroys.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.2'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf, .\examples\resources\gns3_project\resource.tf $d
Push-Location $d
terraform apply -auto-approve
terraform plan
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: apply ends `Apply complete! Resources: 1 added, 0 changed, 0 destroyed.` and project `tf-example-project` appears in the GNS3 GUI. `terraform plan` prints `No changes. Your infrastructure matches the configuration.` Destroy ends `Destroy complete! Resources: 1 destroyed.` and the project directory is gone from disk (seen 2026-10-07 against GNS3 2.2.61 via `Invoke-Build Checklist -Item 1.2`).

Tests: "TestExamples/gns3_project", "TestProjectResource", "TestAccExamples/gns3_project", "TestAccProjectResource"

### 1.3 gns3_node from a built-in template

Applies `examples/resources/gns3_node` (one VPCS node from the built-in template, one template-less VPCS node; no image download), re-plans, and destroys.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.3'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf, .\examples\resources\gns3_node\resource.tf $d
Push-Location $d
terraform apply -auto-approve
terraform state show gns3_node.pc1
terraform plan
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: apply ends `3 added`, and project `tf-example-node` shows PC1 and PC2 in the GUI. `state show` lists `node_type = "vpcs"`, `status = "stopped"`, a numeric `console` (5002), `symbol = ":/symbols/vpcs_guest.svg"` and `ports` with one entry: `adapter_number = 0`, `port_number = 0`, `name = "Ethernet0"`, `link_type = "ethernet"`. `terraform plan` prints `No changes.`: `pc2.properties` keeps `startup_script = "set pcname PC2"`, read back from the node's `startup.vpc` file. Destroy ends `3 destroyed` (seen 2026-10-07 against GNS3 2.2.61).

Tests: "TestExamples/gns3_node", "TestNodeResource", "TestAccExamples/gns3_node", "TestAccNodeResource"

### 1.4 gns3_link between two VPCS nodes, then ping

Applies `examples/resources/gns3_link` (two started VPCS nodes and a link), sets addresses and pings across through the VPCS consoles, then destroys.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.4'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf, .\examples\resources\gns3_link\resource.tf $d
Push-Location $d
terraform apply -auto-approve
terraform plan
$consoles = @{}
(terraform show -json | ConvertFrom-Json).values.root_module.resources | Where-Object type -eq 'gns3_node' |
    ForEach-Object { $consoles[$_.values.name] = $_.values.console }
# Types commands into a VPCS telnet console (the same one the GUI opens) and prints its answers.
function Invoke-VpcsConsole([int] $Port, [string[]] $Commands, [int] $WaitMs) {
    $tcp = [Net.Sockets.TcpClient]::new('127.0.0.1', $Port)
    $stream = $tcp.GetStream(); $buffer = [byte[]]::new(65536); $text = [Text.StringBuilder]::new()
    $drain = {
        Start-Sleep -Milliseconds $WaitMs
        while ($stream.DataAvailable) {
            $n = $stream.Read($buffer, 0, $buffer.Length)
            for ($i = 0; $i -lt $n; $i++) {
                if ($buffer[$i] -eq 255) { $i += 2; continue }   # telnet IAC negotiation
                if ($buffer[$i] -ge 32 -or $buffer[$i] -eq 10) { [void]$text.Append([char]$buffer[$i]) }
            }
        }
    }
    & $drain
    foreach ($command in $Commands) {
        $bytes = [Text.Encoding]::ASCII.GetBytes("$command`r`n"); $stream.Write($bytes, 0, $bytes.Length)
        & $drain
    }
    $tcp.Close()
    $text.ToString() -split "`n" | Where-Object { $_.Trim() }
}
"--- PC1 console (port $($consoles['PC1']))"
Invoke-VpcsConsole -Port $consoles['PC1'] -Commands 'ip 10.0.0.1/24' -WaitMs 3000
"--- PC2 console (port $($consoles['PC2']))"
Invoke-VpcsConsole -Port $consoles['PC2'] -Commands 'ip 10.0.0.2/24', 'ping 10.0.0.1' -WaitMs 7000
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: apply ends `4 added`; PC1 and PC2 are started with a link between their `e0` ports. `terraform plan` prints `No changes.` The block then types into the two VPCS telnet consoles itself (the same consoles the GUI opens): PC1 answers `PC1> ip 10.0.0.1/24` / `Checking for duplicate address...`; PC2 answers `PC1 : 10.0.0.2 255.255.255.0` (VPCS names every instance PC1 in its own prompt line) and `ping 10.0.0.1` prints five lines `84 bytes from 10.0.0.1 icmp_seq=1 ttl=64 time=0.625 ms` … `icmp_seq=5`. Destroy ends `4 destroyed` (seen 2026-10-07 against GNS3 2.2.61; the project DELETE got one 409 "Cannot delete project directory … [WinError 32]" and the retry succeeded, see docs/api-drift.md).

Tests: "TestExamples/gns3_link", "TestLinkResource", "TestAccExamples/gns3_link", "TestAccLinkResource" (none of them pings)

### 1.5 terraform import of each resource

Applies the link example, drops all three resource types from state, imports them back by their documented IDs, re-plans, and destroys.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.5'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf, .\examples\resources\gns3_link\resource.tf $d
Push-Location $d
terraform apply -auto-approve
$state = terraform show -json | ConvertFrom-Json
$r  = @{}; $state.values.root_module.resources | ForEach-Object { $r[$_.address] = $_.values }
$pid_ = $r['gns3_project.lab'].project_id
terraform state rm gns3_link.pc1_pc2 gns3_node.pc1 gns3_node.pc2 gns3_project.lab
terraform import gns3_project.lab $pid_
terraform import gns3_node.pc1 "$pid_/$($r['gns3_node.pc1'].node_id)"
terraform import gns3_node.pc2 "$pid_/$($r['gns3_node.pc2'].node_id)"
terraform import gns3_link.pc1_pc2 "$pid_/$($r['gns3_link.pc1_pc2'].link_id)"
terraform plan
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect: four `Import successful!` messages. Then `terraform plan` shows only `start_on_create` going from `false` to `true` on `gns3_node.pc1` and `gns3_node.pc2` (`Plan: 0 to add, 2 to change, 0 to destroy.`), as in-place updates that make no API call. Import can't know a create-time flag; every other attribute matches. Destroy ends `4 destroyed` (seen 2026-10-07 against GNS3 2.2.61).

Tests: "TestProjectResource", "TestNodeResource", "TestLinkResource" (their ImportState steps), and the matching TestAcc* tests

### 1.6 tfplugindocs validate

Regenerates `docs/` and validates it.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-name gns3
go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs validate --provider-name gns3
$LASTEXITCODE
git diff --name-only -- docs
```

Expect: generate ends `rendering "resources\\project.md.tmpl"`. Validate prints its checks (`running mixed directories check`, `running file mismatch check`, ...) with no error lines, and `$LASTEXITCODE` is `0`. `git diff --name-only -- docs` prints nothing, which means the regenerated docs match what is staged or committed (seen 2026-10-07).

Tests: none

### 1.7 Dogfood: the provider schema as a TerraformGraph input

Reads this provider's schema through the dev override and builds a TerraformGraph schema graph from it.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.7'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf $d
Remove-Module TerraformAST, TerraformGraph -Force -ErrorAction SilentlyContinue
Import-Module C:\__Code\TerraformGraph\src\TerraformGraph\TerraformGraph.psd1
$g = Get-TerraformProviderSchema -Path $d | ConvertTo-TerraformSchemaGraph
'Nodes: ' + $g.Nodes.Count
'Edges: ' + $g.Edges.Count
$g.Nodes | Group-Object Kind | Select-Object Count, Name
Remove-Item -Recurse -Force $d
```

Expect: `Nodes: 104`, `Edges: 103`, grouped as 92 Attribute, 1 Block, 5 DataSource, 1 Provider, 5 Resource (seen 2026-10-16 with the `gns3_template` resource; before it, 93 nodes and 92 edges with 82 Attribute and 4 Resource, seen 2026-10-15 with the `gns3_image` resource and data source; before those, 77 nodes and 76 edges, seen 2026-10-07 against TerraformGraph 0.14.0). TerraformGraph may first print a line suggesting `Install-TerraformGraphSkill`; it does not affect the counts. No GNS3 server is needed. `Get-TerraformProviderSchema -Path` never runs `terraform init`, which would fail under a dev override.

Tests: none

### 1.8 GNS3 server status

Reports whether GNS3 is installed (uninstall key or `C:\Program Files\GNS3`), its version, whether `gns3server` runs and on which port, and what `GET /v2/version` answers. Installs and starts nothing.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
Invoke-Build Gns3Status
```

Expect: `Installed : True`, `InstalledVersion : 2.2.61`, `InstallFolder : C:\Program Files\GNS3`, `FoundBy : registry: HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\GNS3`. With a server up (`Invoke-Build Gns3Start`): `ServerRunning : True`, `ListeningOn : 127.0.0.1:3080`, `Answers : True`, `ApiVersion : 2.2.61`, `ApiLocal : True`, and `StartedByBuild` shows the PID when Gns3Start started it. With no server: `ServerRunning : False`, `Answers : False` (both seen 2026-10-07).

Tests: none

### 1.9 Acceptance tests through the build

Runs every `TestAcc*` test against a live server, starting one with `Gns3Start` when nothing answers and stopping it afterwards only if this run started it. The log is `acc-run-<timestamp>.log` in the repo root (gitignored).

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
Invoke-Build TestAcc -AutoStart
```

Expect: fourteen `--- PASS: TestAcc…` lines (`TestAccComputeDataSource`, `TestAccImageDataSource`, `TestAccImageResource`, `TestAccImageResourceSourceURL`, `TestAccLinkResource`, `TestAccNodeResource`, `TestAccNodeStartupConfig`, `TestAccProjectDataSource`, `TestAccProjectResource`, `TestAccExamples`, `TestAccTemplateDataSource`, `TestAccTemplateResourceVpcs`, `TestAccTemplateResourceQemu`, `TestAccVersionDataSource`) and one `--- SKIP: TestAccNodeStartupConfigDynamips` ("no Dynamips template on the server: add an IOS router template …") on a server without an IOS router template. `TestAccExamples` passes `gns3_link`, `gns3_node`, `gns3_project` and `gns3_template`, and skips `gns3_image` with "example not applied: downloads a ~612 MiB VyOS ISO …". Then `ok  github.com/JerryBalmer1/terraform-provider-gns3/internal/provider` and `Acceptance tests passed. Log: …\acc-run-<timestamp>.log` (seen 2026-10-16 against GNS3 2.2.61; the test binary took 50 s. On 2026-10-15, before `gns3_template` and with `TestAccNodeStartupConfig` not yet listed here, it was eleven passes in 33 s). The three image tests leave `tf-acc-image*.img` files in the server's QEMU images folder, because GNS3 2.2 cannot delete images. With `-AutoStart` that folder is `$env:TEMP\gns3\data\images\QEMU`.

Tests: every TestAcc* test
### 1.10 Images on a compute

Lists the qemu, dynamips and iou images on the local compute, and the Docker images its daemon has, through the controller API (`Invoke-Build Gns3Images`). Downloads and uploads nothing.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
Invoke-Build Gns3Images
```

Expect: `iou: HTTP 404, GET /iou/images not found (this compute has no iou support, or the compute does not exist)` in yellow, then `Images on compute 'local' at http://127.0.0.1:3080:` and a table with the columns `Emulator Filename SizeMB MD5 Path`. On a fresh 2.2.61 server the table has 16 qemu rows: `OVMF_CODE.fd`, `OVMF_CODE_4M.fd`, `OVMF_VARS.fd`, `OVMF_VARS_4M.fd` and `empty8G.qcow2` … `empty1T.qcow2`. `empty8G.qcow2` has MD5 `bfd65172dea027c3fc2eb5dfa3a7c2b9`. Files uploaded earlier, such as `tf-acc-image*.img`, add rows. There are no dynamips rows. The last line is `docker: HTTP 404, GET /docker/images not found …`, because a Windows compute has no IOU or Docker (seen 2026-10-15 against GNS3 2.2.61 on Windows, started by `Gns3Start`). On a GNS3 VM compute (`-ComputeId vm`), iou images would be table rows and docker would print a list of `repo:tag` names (not yet seen: needs a GNS3 VM).

Tests: "TestListImages", "TestListImagesEmpty", "TestListDockerImages" (client fixtures; the task itself is not tested in Go)

### 1.11 gns3_image upload, data source, destroy

Uploads a small generated file with `gns3_image`, reads it back with the `gns3_image` data source, re-plans, destroys, and shows that the file is still on the compute (GNS3 2.2 cannot delete images).

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.11'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf $d
$name = "tf-check-$(Get-Date -Format 'yyyyMMddHHmmss').img"
$src = Join-Path $d 'image.img'
Set-Content -LiteralPath $src -Value "manual check image $name" -NoNewline -Encoding ascii
"md5 of the source: $((Get-FileHash $src -Algorithm MD5).Hash.ToLower())"
@"
resource "gns3_image" "check" {
  emulator    = "qemu"
  filename    = "$name"
  source_path = "$($src -replace '\\', '/')"
  md5sum      = filemd5("$($src -replace '\\', '/')")
}

data "gns3_image" "check" {
  emulator = "qemu"
  filename = gns3_image.check.filename
}

output "listed" {
  value = "`${data.gns3_image.check.path} `${data.gns3_image.check.filesize} `${data.gns3_image.check.md5sum}"
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
Push-Location $d
terraform apply -auto-approve
terraform plan
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
"still on the compute after destroy: " + [bool]((Invoke-RestMethod "$gns3/v2/computes/local/qemu/images") | ForEach-Object { $_ } | Where-Object filename -eq $name)
```

Expect: `md5 of the source: <md5>`. Apply plans `gns3_image.check` with `md5sum` already set to that MD5 and `path` and `filesize` known after apply. It ends `Apply complete! Resources: 1 added, 0 changed, 0 destroyed.` with `listed = "tf-check-<timestamp>.img 46 <md5>"`. `terraform plan` prints `No changes.` Destroy prints the warning `GNS3 image left on the compute` ("GNS3 2.2 has no API to delete images, so \"tf-check-<timestamp>.img\" stays in the qemu images folder on compute \"local\" … It was removed from Terraform state only.") and ends `Destroy complete! Resources: 1 destroyed.` The last line is `still on the compute after destroy: True`. Delete the file from the compute's QEMU images folder by hand if needed (seen 2026-10-15 against GNS3 2.2.61).

Tests: "TestImageResource", "TestImageDataSource", "TestAccImageResource", "TestAccImageDataSource"

### 1.12 gns3_template create, property update, delete, built-in refusal

Creates a user VPCS template with `gns3_template`, changes one property in place, reads it back from the API, tries to import the built-in VPCS template, destroys, and shows the template is gone. Starts nothing.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$d = Join-Path $env:TEMP 'gns3-check-1.12'; New-Item -ItemType Directory -Force $d | Out-Null
Copy-Item .\examples\provider\provider.tf $d
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
function Write-Check($ConsoleType) {
@"
resource "gns3_template" "check" {
  name          = "tf-check-template"
  template_type = "vpcs"
  properties    = jsonencode({ console_type = "$ConsoleType" })
}

resource "gns3_template" "builtin" {
  name          = "VPCS"
  template_type = "vpcs"
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
}
Push-Location $d
Write-Check 'none'
terraform apply -auto-approve -target gns3_template.check
$id = (terraform state show -no-color gns3_template.check | Select-String 'template_id\s+=\s+"([^"]+)"').Matches[0].Groups[1].Value
"console_type on the server: " + (Invoke-RestMethod "$gns3/v2/templates/$id").console_type
Write-Check 'telnet'
terraform apply -auto-approve -target gns3_template.check
"console_type on the server: " + (Invoke-RestMethod "$gns3/v2/templates/$id").console_type
terraform import gns3_template.builtin 19021f99-e36f-394d-b4a1-8aaa902ab9cc
terraform destroy -auto-approve -target gns3_template.check
Pop-Location; Remove-Item -Recurse -Force $d
"template left after destroy: " + [bool](Invoke-RestMethod "$gns3/v2/templates" | ForEach-Object { $_ } | Where-Object template_id -eq $id)
```

Expect: the first apply plans `gns3_template.check` with `properties = jsonencode({ console_type = "none" })`, `compute_id = "local"` and the other attributes known after apply, and ends `Apply complete! Resources: 1 added, 0 changed, 0 destroyed.`, then `console_type on the server: none`. The second apply shows `~ console_type = "none" -> "telnet"` as an in-place update and ends `Resources: 0 added, 1 changed, 0 destroyed.`, then `console_type on the server: telnet`. The import fails with `Error: Built-in GNS3 template` ("Template \"VPCS\" (19021f99-e36f-394d-b4a1-8aaa902ab9cc) ships with GNS3 and cannot be managed by gns3_template: GNS3 refuses to delete it (HTTP 409). …"). Destroy shows `category = "guest"`, `default_name_format = "PC{0}"` and `symbol = ":/symbols/vpcs_guest.svg"` filled in by the server and ends `Destroy complete! Resources: 1 destroyed.` The last line is `template left after destroy: False`. Every apply and the destroy also print the "Resource targeting is in effect" warnings, because `-target` keeps the built-in block out of them (seen 2026-10-16 against GNS3 2.2.61).

Tests: "TestTemplateResourceVpcs", "TestAccTemplateResourceVpcs", "TestTemplateResourceQemu", "TestAccTemplateResourceQemu", "TestDeleteBuiltinTemplate"

### 1.13 Closed project: terraform plan opens it (open_closed_projects)

Applies a project with two linked VPCS nodes, closes the project through the API (as closing it in the GUI or restarting the server would), and plans. With the default `open_closed_projects = true` the plan must succeed with no changes, warn that it opened the project, and leave it opened. Then it closes the project again and plans with `open_closed_projects = false`, which must fail with the server's 403 and leave the project closed. Needs a GNS3 2.2 server on 127.0.0.1:3080 (or `GNS3_HOST`/`GNS3_PORT`).

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
$d = Join-Path $env:TEMP 'gns3-check-1.13'; New-Item -ItemType Directory -Force $d | Out-Null
function Write-Check($Provider) {
@"
$Provider

resource "gns3_project" "check" {
  name = "tf-check-closed"
}

resource "gns3_node" "pc1" {
  project_id = gns3_project.check.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC1"
}

resource "gns3_node" "pc2" {
  project_id = gns3_project.check.project_id
  node_type  = "vpcs"
  compute_id = "local"
  name       = "PC2"
  x          = 200
}

resource "gns3_link" "check" {
  project_id = gns3_project.check.project_id
  node {
    node_id        = gns3_node.pc1.node_id
    adapter_number = gns3_node.pc1.ports[0].adapter_number
    port_number    = gns3_node.pc1.ports[0].port_number
  }
  node {
    node_id        = gns3_node.pc2.node_id
    adapter_number = gns3_node.pc2.ports[0].adapter_number
    port_number    = gns3_node.pc2.ports[0].port_number
  }
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
}
Push-Location $d
Write-Check 'provider "gns3" {}'
terraform apply -auto-approve
$id = (terraform state show -no-color gns3_project.check | Select-String 'project_id\s+=\s+"([^"]+)"').Matches[0].Groups[1].Value
Invoke-RestMethod "$gns3/v2/projects/$id/close" -Method Post | Out-Null
"status after close: " + (Invoke-RestMethod "$gns3/v2/projects/$id").status
terraform plan
"status after plan: " + (Invoke-RestMethod "$gns3/v2/projects/$id").status
Invoke-RestMethod "$gns3/v2/projects/$id/close" -Method Post | Out-Null
Write-Check 'provider "gns3" { open_closed_projects = false }'
terraform plan
"status after plan with the flag off: " + (Invoke-RestMethod "$gns3/v2/projects/$id").status
Invoke-RestMethod "$gns3/v2/projects/$id/open" -Method Post | Out-Null
terraform destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect (not yet seen: needs a GNS3 server): the apply ends `Apply complete! Resources: 4 added, 0 changed, 0 destroyed.`, then `status after close: closed`. The first plan refreshes `gns3_node.pc1`, `gns3_node.pc2` and `gns3_link.check`, prints `No changes. Your infrastructure matches the configuration.` and a warning `Opened closed GNS3 project tf-check-closed` that names the project and says its nodes were not started, then `status after plan: opened`. The second plan fails with `Error reading GNS3 node` / `returned HTTP 403: The project is not opened` (once per node and link), then `status after plan with the flag off: closed`. Destroy ends `Destroy complete! Resources: 4 destroyed.` (checked on 2.2.61 by `Invoke-Build Gns3Range -Dev -Scenario closed-project-refresh` only for the first plan).

Tests: "TestClosedProjectRefresh", "TestAccClosedProjectRefresh", "TestClosedProjectFlagOff", "TestAccClosedProjectFlagOff", "TestClosedProjectOpener", "TestAccClosedProjectOpener"


### 1.14 gns3_nat on a NAT-capable compute

Creates a project with one `gns3_nat` and one `gns3_ethernet_switch`, links them, re-plans, and destroys. It needs a server whose compute can create a NAT node: on Windows the VMware `vmnet8` interface (or whatever `default_nat_interface` names in the server config), on Linux `virbr0`. The block first asks the server itself: it creates and deletes a `nat` node in a throwaway project, and stops with the server's answer (HTTP 409 `NAT interface vmnet8 is missing`) when it cannot. The provider's `gns3_nat` calls (create, update, import, delete, a link to a switch) ran against GNS3 2.2.61 on 2026-12-04 through `TestAccNatResource` and the `typed-nat` scenario, with `Invoke-Build Gns3Start -NatInterface <adapter>` naming a host adapter; this block itself has not been run, and none of those runs shows that traffic is NATed. Section 1 needs a GNS3 server (`Invoke-Build Gns3Start`).

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
$tf = if ($env:TERRAFORM_EXE) { $env:TERRAFORM_EXE } else { 'terraform' }
$p = Invoke-RestMethod "$gns3/v2/projects" -Method Post -ContentType application/json -Body (@{ name = 'tf-probe-nat-1.14' } | ConvertTo-Json)
$n = Invoke-RestMethod "$gns3/v2/projects/$($p.project_id)/nodes" -Method Post -ContentType application/json -Body (@{ name = 'nat-probe'; node_type = 'nat'; compute_id = 'local' } | ConvertTo-Json) -SkipHttpErrorCheck -StatusCodeVariable sc
"probe: HTTP $sc"
Invoke-RestMethod "$gns3/v2/projects/$($p.project_id)/close" -Method Post | Out-Null
Invoke-RestMethod "$gns3/v2/projects/$($p.project_id)" -Method Delete | Out-Null
if ($sc -ne 201) { throw "This compute cannot create a NAT node: $($n.message)" }
$d = Join-Path $env:TEMP 'gns3-check-1.14'; New-Item -ItemType Directory -Force $d | Out-Null
@"
provider "gns3" {}

resource "gns3_project" "check" {
  name = "tf-check-nat"
}

resource "gns3_ethernet_switch" "sw" {
  project_id = gns3_project.check.project_id
  name       = "SW1"
}

resource "gns3_nat" "internet" {
  project_id = gns3_project.check.project_id
  name       = "NAT1"
}

resource "gns3_link" "nat_sw" {
  project_id = gns3_project.check.project_id
  node {
    node_id        = gns3_nat.internet.node_id
    adapter_number = gns3_nat.internet.ports[0].adapter_number
    port_number    = gns3_nat.internet.ports[0].port_number
  }
  node {
    node_id        = gns3_ethernet_switch.sw.node_id
    adapter_number = gns3_ethernet_switch.sw.ports[0].adapter_number
    port_number    = gns3_ethernet_switch.sw.ports[0].port_number
  }
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
Push-Location $d
& $tf apply -auto-approve
& $tf state show -no-color gns3_nat.internet
& $tf plan -detailed-exitcode
"plan exit code: $LASTEXITCODE"
& $tf destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect (this block not yet seen; the same calls passed in TestAccNatResource and the typed-nat scenario on 2026-12-04, GNS3 2.2.61, which saw one port `nat0` (adapter 0, port 0, `ethernet`) and a null `console`; traffic through NAT never checked): `probe: HTTP 201`, then an apply ending `Apply complete! Resources: 4 added, 0 changed, 0 destroyed.`; `state show` lists `gns3_nat.internet` with the common attributes, a `ports` list with one entry (the fake models it as `nat0`, adapter 0, port 0, `ethernet`; the real shape is what this item confirms) and a `console` that may be null; the plan prints `No changes.` and `plan exit code: 0`; destroy ends `Destroy complete! Resources: 4 destroyed.` On a host without the interface the first lines say `probe: HTTP 409` and the block throws `NAT interface vmnet8 is missing...`; that is the answer, not a failure of the provider.

Tests: "TestNatResource", "TestAccNatResource" (skips when the server answers the 409), "TestNatResourceUnavailable"; the scenario `typed-nat` covers the link to a switch (no Go test links a NAT node)

### 1.15 Packet capture on a link (gns3_start_capture, gns3_stop_capture)

Builds two VPCS nodes and a link, starts both nodes and a capture from an `after_create` trigger, shows the link's capture attributes and fetches the capture's size through the API, stops the capture with `terraform apply -invoke`, shows the attributes again, and destroys. Needs Terraform 1.14 or later and a GNS3 server. A capture needs a running device on the link, which is why the trigger starts the nodes first.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
$tf = if ($env:TERRAFORM_EXE) { $env:TERRAFORM_EXE } else { 'terraform' }
$d = Join-Path $env:TEMP 'gns3-check-1.15'; New-Item -ItemType Directory -Force $d | Out-Null
@"
provider "gns3" {}

resource "gns3_project" "check" {
  name = "tf-check-capture"
}

data "gns3_template" "vpcs" {
  name = "VPCS"
}

resource "gns3_node" "pc1" {
  project_id  = gns3_project.check.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC1"
}

resource "gns3_node" "pc2" {
  project_id  = gns3_project.check.project_id
  template_id = data.gns3_template.vpcs.template_id
  name        = "PC2"
  x           = 200
}

action "gns3_start_nodes" "start" {
  config {
    project_id = gns3_project.check.project_id
  }
}

action "gns3_start_capture" "cap" {
  config {
    project_id        = gns3_project.check.project_id
    link_id           = gns3_link.l.link_id
    capture_file_name = "tf-check.pcap"
    data_link_type    = "DLT_EN10MB"
  }
}

action "gns3_stop_capture" "cap" {
  config {
    project_id = gns3_project.check.project_id
    link_id    = gns3_link.l.link_id
  }
}

resource "gns3_link" "l" {
  project_id = gns3_project.check.project_id
  node {
    node_id        = gns3_node.pc1.node_id
    adapter_number = gns3_node.pc1.ports[0].adapter_number
    port_number    = gns3_node.pc1.ports[0].port_number
  }
  node {
    node_id        = gns3_node.pc2.node_id
    adapter_number = gns3_node.pc2.ports[0].adapter_number
    port_number    = gns3_node.pc2.ports[0].port_number
  }
  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.gns3_start_nodes.start, action.gns3_start_capture.cap]
    }
  }
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
Push-Location $d
& $tf apply -auto-approve
& $tf state show -no-color gns3_link.l
& $tf plan -detailed-exitcode
"plan exit code after start: $LASTEXITCODE"
& $tf apply -auto-approve -invoke=action.gns3_stop_capture.cap
& $tf apply -refresh-only -auto-approve
& $tf state show -no-color gns3_link.l
& $tf plan -detailed-exitcode
"plan exit code after stop: $LASTEXITCODE"
& $tf destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect (not yet seen: needs a GNS3 server): the first `state show` lists `gns3_link.l` with `capturing = true`, `capture_file_name = "tf-check.pcap"`, a `capture_file_path` ending `tf-check.pcap` (a path on the machine the GNS3 server runs on) and `capture_compute_id = "local"`; `plan exit code after start: 0`; after the stop action and the refresh the second `state show` has `capturing = false` while `capture_file_name` and `capture_file_path` keep their values; `plan exit code after stop: 0`; destroy ends `Destroy complete! Resources: 4 destroyed.` (project, two nodes, link). Starting a capture while both nodes are stopped fails with HTTP 409 `Cannot capture because there is no running device on this link`, and the action's error adds a line saying to run `gns3_start_nodes` first. Seen on GNS3 2.2.61 through the Go tests and the `capture-on-link` scenario; this block itself is not run.

Tests: "TestLinkCapture", "TestAccLinkCapture", "TestCaptureAction", "TestAccCaptureAction", "TestCaptureNeedsRunningDevice", "TestAccCaptureNeedsRunningDevice", "TestCaptureDataLinkTypeValidated"; the scenario `capture-on-link`

### 1.16 gns3_drawing: shape, label, lock, import

Creates a project with two drawings (a label, and a locked box behind the nodes), re-plans, reads one back through the API, imports the label into a second state, and destroys. The locked drawing is unlocked by the provider before it is deleted, because GNS3 refuses to delete a locked drawing.

```powershell
Set-Location 'C:\__Code\terraform-provider-gns3'
go install .
$bin = go env GOBIN; if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
$env:TF_CLI_CONFIG_FILE = Join-Path $env:TEMP 'gns3-dev.tfrc'
@"
provider_installation {
  dev_overrides {
    "JerryBalmer1/gns3" = "$($bin -replace '\\', '/')"
  }
  direct {}
}
"@ | Set-Content -Path $env:TF_CLI_CONFIG_FILE -Encoding ascii
$gns3 = "http://$(if ($env:GNS3_HOST) { $env:GNS3_HOST } else { '127.0.0.1' }):$(if ($env:GNS3_PORT) { $env:GNS3_PORT } else { 3080 })"
$tf = if ($env:TERRAFORM_EXE) { $env:TERRAFORM_EXE } else { 'terraform' }
$d = Join-Path $env:TEMP 'gns3-check-1.16'; New-Item -ItemType Directory -Force $d | Out-Null
@"
provider "gns3" {}

resource "gns3_project" "check" {
  name = "tf-check-drawing"
}

resource "gns3_drawing" "caption" {
  project_id = gns3_project.check.project_id
  svg        = "<svg height=\"30\" width=\"200\"><text x=\"0\" y=\"20\" font-size=\"18\">Core network</text></svg>"
  x          = -100
  y          = -120
}

resource "gns3_drawing" "box" {
  project_id = gns3_project.check.project_id
  svg        = "<svg height=\"160\" width=\"360\"><rect width=\"360\" height=\"160\" fill=\"none\" stroke=\"#808080\" stroke-width=\"2\" /></svg>"
  x          = -180
  y          = -80
  z          = 0
  locked     = true
}
"@ | Set-Content -Path (Join-Path $d 'main.tf') -Encoding ascii
Push-Location $d
& $tf apply -auto-approve
& $tf plan -detailed-exitcode
"plan exit code: $LASTEXITCODE"
$out = (& $tf show -json | ConvertFrom-Json).values.root_module.resources
$caption = $out | Where-Object address -eq 'gns3_drawing.caption'
$box = $out | Where-Object address -eq 'gns3_drawing.box'
Invoke-RestMethod "$gns3/v2/projects/$($caption.values.project_id)/drawings" | ForEach-Object { $_ } | ForEach-Object { "server: x=$($_.x) y=$($_.y) z=$($_.z) locked=$($_.locked)" }
"import id: $($caption.values.project_id)/$($caption.values.drawing_id)"
& $tf destroy -auto-approve
Pop-Location; Remove-Item -Recurse -Force $d
```

Expect (not yet seen: needs a GNS3 server): the apply ends `Apply complete! Resources: 3 added, 0 changed, 0 destroyed.`; `plan exit code: 0`; two `server:` lines, one `x=-100 y=-120 z=2 locked=False` (the server's default `z` is 2) and one `x=-180 y=-80 z=0 locked=True`; an `import id:` line of the form `<project_id>/<drawing_id>`; destroy ends `Destroy complete! Resources: 3 destroyed.` with no 409 about a locked drawing. In the GNS3 GUI (open the project before the destroy) the caption reads "Core network" and the grey box sits behind the nodes and cannot be dragged. Seen on GNS3 2.2.61 through the Go tests and the `drawing-basic` scenario; this block itself is not run.

Tests: "TestDrawingResource", "TestAccDrawingResource", "TestDrawingIdentity", "TestAccDrawingIdentity", "TestDrawingValidation", "TestAccDrawingValidation", "TestDrawingClosedProject", "TestAccDrawingClosedProject"; the scenario `drawing-basic`

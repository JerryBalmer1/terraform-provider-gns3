---
# repo-specific: terraform-provider-gns3
name: probe
description: Check how a live GNS3 2.2 server (Invoke-Build Gns3Start) or a 3.x server in Docker (Invoke-Build Gns3V3Start) really behaves, and record the findings in docs/api-drift.md or docs/api-drift-v3.md. Use before trusting the API docs for a new endpoint or behaviour.
---

## When to use

Before building on an endpoint whose behaviour the 2.2.52 docs leave unclear, or when a test and the docs disagree.

## Steps

1. `Invoke-Build Gns3Status`. If a server already answers on 3080 and `StartedByBuild` is empty, it is Jerry's (the GUI). Don't probe it. Use another port: `Invoke-Build Gns3Start -Gns3Port 3090`. Otherwise `Invoke-Build Gns3Start`. Its config and data live under `$env:TEMP\gns3`.
2. Use `Invoke-RestMethod` against `http://127.0.0.1:<port>/v2/...`. **Array trap:** pwsh 7 writes a JSON array to the pipeline as one object, so unroll lists: `Invoke-RestMethod "$s/v2/projects" | ForEach-Object { $_ }`.
3. Use throwaway names prefixed `tf-probe-`:
   ```powershell
   $s = 'http://127.0.0.1:3080'
   $p = Invoke-RestMethod "$s/v2/projects" -Method Post -ContentType application/json -Body (@{ name = 'tf-probe' } | ConvertTo-Json)
   $n = Invoke-RestMethod "$s/v2/projects/$($p.project_id)/nodes" -Method Post -ContentType application/json -Body (@{ name = 'PC1'; node_type = 'vpcs'; compute_id = 'local' } | ConvertTo-Json)
   Invoke-RestMethod "$s/v2/projects/$($p.project_id)/nodes/$($n.node_id)/files/startup.vpc" -Method Post -Body "set pcname PC1`n"
   Invoke-RestMethod "$s/v2/projects/$($p.project_id)/nodes/$($n.node_id)/files/startup.vpc"
   Invoke-RestMethod "$s/v2/projects/$($p.project_id)/nodes/$($n.node_id)" -Method Delete
   Invoke-RestMethod "$s/v2/projects/$($p.project_id)/close" -Method Post
   Invoke-RestMethod "$s/v2/projects/$($p.project_id)" -Method Delete
   ```
   Every probe deletes what it created, in that order.
4. **Record the fixtures** for every endpoint the probe covered while the objects still exist, one call each, with `Invoke-Build RecordFixture` (before the cleanup in step 3):
   ```powershell
   Invoke-Build RecordFixture -Name snapshots/list -Method GET -Path "/v2/projects/$($p.project_id)/snapshots"
   Invoke-Build RecordFixture -Name snapshots/create -Method POST -Path "/v2/projects/$($p.project_id)/snapshots" -Body '{"name":"snap1"}' -Source https://gns3-server.readthedocs.io/en/stable/api/v2/controller/snapshot/projectsprojectidsnapshots.html
   ```
   It makes the call itself, so a recorded POST creates what it says: delete that too. It writes `pkg/gns3/testdata/<Name>.json` with `_header` `recorded from GNS3 <version> on <date>`, the request and the live response (`body` for JSON, `text` otherwise). It refuses a server that Gns3Start didn't start, a `-Name` that isn't `<area>/<name>`, and a new fixture without `-Source` (the docs page). An existing fixture keeps its `_source` and `_notes`; check the notes still hold and update the replay test's IDs.
   Three more switches:
   - `-BodyFile <path>` sends a file's bytes as `application/octet-stream` and records them as the request `text`: use it for node-file writes (raw, non-JSON). The file must be UTF-8. `-Body` (JSON) and `-BodyFile` are alternatives.
   ```powershell
   Invoke-Build RecordFixture -Name nodes/file_write_private -Method POST -Path "/v2/projects/$($p.project_id)/nodes/$($n.node_id)/files/configs/i1_private-config.cfg" -BodyFile .\private.cfg -Source <docs URL>
   ```
   - `-ExpectStatus <n>` records a call that is meant to fail (403 on a closed project, 409 on a duplicate) and writes nothing when the server answers a different status.
   ```powershell
   Invoke-Build RecordFixture -Name nodes/get_closed_403 -Method GET -Path "/v2/projects/$($p.project_id)/nodes/$($n.node_id)" -ExpectStatus 403 -Source <docs URL>
   ```
   - `-Notes <text>` writes `_notes` at record time: say what differs from the docs sample. It replaces `_notes` kept from an existing fixture.
5. `Invoke-Build Gns3Stop`. It stops only the server Gns3Start recorded.
6. Record the finding in `docs/api-drift.md` under the right section: endpoint and docs link, **Docs:**, **2.2.x:** (the version `GET /v2/version` reported, the date and how the server was started), and **Client now:**.

## GNS3 3.x server (v3 probes)

The 3.x server has no Windows build. It runs in the Docker container `tf-gns3-v3` (built from `test/gns3-v3/Dockerfile`), which `Gns3V3Start` makes and `Gns3V3Stop` removes; neither touches any other container or the Windows 2.2 server.

1. `Invoke-Build Preflight -V3` (docker present and its daemon running), then `Invoke-Build Gns3V3Status`. Port 3181 on 127.0.0.1 unless `-Gns3Port` is given. A 2.2 server on 3080 is Jerry's: leave it.
2. `Invoke-Build Gns3V3Start` (builds the image on first use, a few minutes; add `-Consoles` only when you need telnet to node consoles and no 2.2 server holds ports 5000-5100). Login `admin` / `admin`.
3. Get a token and send it as a bearer. `GET /v3/version` is the only call that needs none:
   ```powershell
   $s = 'http://127.0.0.1:3181'
   $tok = (Invoke-RestMethod "$s/v3/access/users/authenticate" -Method Post -ContentType application/json -Body '{"username":"admin","password":"admin"}').access_token
   $h = @{ Authorization = "Bearer $tok" }
   $p = Invoke-RestMethod "$s/v3/projects" -Headers $h -Method Post -ContentType application/json -Body (@{ name = 'tf-probe' } | ConvertTo-Json)
   ```
   The array trap applies as in step 2 above: `Invoke-RestMethod "$s/v3/projects" -Headers $h | ForEach-Object { $_ }`. Use `-SkipHttpErrorCheck` with `Invoke-WebRequest` to read a 4xx body.
4. v3 differences that bite a probe script: single node `start` needs a JSON body (`{}`); an error body is `{"message"}` with no `status` (unknown routes answer `{"detail"}`); a non-UUID id is 422, not 404; `GET /v3/computes/local` is a 500. Details in `docs/api-drift-v3.md`. **Do not name a PowerShell variable `$t`/`$T` next to a token held in `$T`:** variable names are case-insensitive.
5. Record fixtures with `-V3`; the call runs against the container and the fixture goes to `pkg/gns3/testdata/v3/`:
   ```powershell
   Invoke-Build RecordFixture -V3 -Name projects/get -Method GET -Path "/v3/projects/$($p.project_id)"
   Invoke-Build RecordFixture -V3 -Name auth/no_token_401 -Method GET -Path /v3/projects -NoAuth -ExpectStatus 401
   ```
   `-NoAuth` sends no token, `-Token <t>` sends that one. `-Source` is optional on v3 (the default `_source` is the server's OpenAPI document, `GET /openapi.json`). The other switches (`-Body`, `-BodyFile`, `-ExpectStatus`, `-Notes`) work as for v2. A form-encoded body (`POST /v3/access/users/login`) cannot be recorded: probe it with curl and say so in the notes.
6. Delete everything the probe made (a v3 project delete takes its nodes with it; delete user templates and images separately), then `Invoke-Build Gns3V3Stop`. Record findings in `docs/api-drift-v3.md`, not `docs/api-drift.md`.

## Stop and ask when

- The probe disagrees with the docs. Record it, then ask before changing the client.
- The only server available is Jerry's GUI server, or a step would touch `%APPDATA%\GNS3` or `Documents\GNS3`. **Never probe Jerry's real GNS3 data directory.**
- A probe would leave something behind that the API can't remove (images can't be deleted in 2.2).

## Report

Use the report-template skill. Put the server version, the port and each finding (with its `api-drift.md` heading) under Summary.

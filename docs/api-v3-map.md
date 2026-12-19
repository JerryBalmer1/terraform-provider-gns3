# GNS3 v2 to v3 API map

Up: [README](../README.md)

See also: [API drift, 2.2.52 docs vs 2.2.61](api-drift.md), [GNS3 install record](gns3-install.md), [Provider docs](index.md)

Every v2 endpoint this provider calls, its v3 equivalent, and what differs. The v3 column and every field list come from the running server's own OpenAPI document (`GET /openapi.json` on GNS3 **3.0.6**, started by `Invoke-Build Gns3V3Start`, see [gns3-install.md](gns3-install.md)); behaviour notes marked "probed" were seen on that server. v2 statements are the ones already recorded in [api-drift.md](api-drift.md) and the client's comments (GNS3 2.2.61).

Verdicts: **same** = the provider's call works with only the `/v2` to `/v3` prefix swapped; **changed** = path, status code or behaviour differs and the v3 client (`pkg/gns3/v3.go`) compensates; **removed** = the v2 endpoint has no v3 counterpart (none now); **new** = a v3 endpoint the provider now uses with no v2 counterpart. "Ported" says whether the v3 client implements it and a test ran it against 3.0.6.

Both generations answer errors as `{"message": "..."}` (v3 validation errors are 422 with the text in `message` on 3.0.6). The project id, node id and link id path parameters are UUIDs on both.

| Area | v2 call | v3 call | Verdict | Ported | Differences |
|---|---|---|---|---|---|
| Version | `GET /v2/version` | `GET /v3/version` | same | yes | Path prefix only. v3 adds `controller_host` (ignored). v3 answers it without a token. The client detects v2 or v3 from which of the two paths answers (v2 first; a 404 means try v3). |
| Projects | `GET /v2/projects` | `GET /v3/projects` | same | yes | Prefix. v3 response adds `zoom`, `show_layers`, `snap_to_grid`, `show_interface_labels`, `drawing_grid_size`, `supplier`, `variables`; the client ignores them. |
| Projects | `GET /v2/projects/{id}` | `GET /v3/projects/{id}` | same | yes | Prefix. 404 body `{"message": ...}` on both. |
| Projects | `POST /v2/projects` | `POST /v3/projects` | same | yes | 201 on both; the project comes back opened. Every field the provider sends is accepted. |
| Projects | `PUT /v2/projects/{id}` | `PUT /v3/projects/{id}` | same | yes | Prefix. Same fields. |
| Projects | `POST /v2/projects/{id}/open` | `POST /v3/projects/{id}/open` | same | yes | 201 with the project on both. |
| Projects | `POST /v2/projects/{id}/close` | `POST /v3/projects/{id}/close` | same | yes | 204 on both. A closed project answers 403 `The project is not opened` for single-node calls and bulk node calls on both generations (probed on 3.0.6); `GET .../links` and `GET .../nodes` answer 200 `[]` on 3.0.6. |
| Projects | `DELETE /v2/projects/{id}` | `DELETE /v3/projects/{id}` | same | yes | 204 on both. |
| Templates | `GET /v2/templates` | `GET /v3/templates` | same | yes | Prefix. Template ids of the built-ins differ per server version (VPCS is `19021f99-...` on 2.2, `52136454-...` on 3.0.6), and the default `symbol` set differs (`:/symbols/vpcs_guest.svg` on 2.2.61, `:/symbols/affinity/square/blue/client.svg` on 3.0.6); neither matters to configurations that read the template by name. |
| Templates | `GET /v2/templates/{id}` | `GET /v3/templates/{id}` | same | yes | Prefix. Type-specific fields stay flat at the top level of the body. |
| Templates | `POST /v2/templates` | `POST /v3/templates` | changed | yes | 2.2.61 refuses a key the template type does not have (400 `'ram' was unexpected`); 3.0.6 accepts it and drops it from the stored template. `v3Client.CreateTemplate` turns a dropped key into the same refusal (and deletes what it just created), so the provider's trial create works unchanged. v3 adds `created_at`, `updated_at`, `usage`, `version` to the answer. |
| Templates | `PUT /v2/templates/{id}` | `PUT /v3/templates/{id}` | changed | yes | A built-in template answers 403 `cannot be updated because it is built-in` (v2: 409 on delete, see below). Unknown keys are dropped, as on create; the provider validates with the trial create first. |
| Templates | `DELETE /v2/templates/{id}` | `DELETE /v3/templates/{id}` | changed | yes | A built-in template answers 403 `cannot be deleted because it is built-in` (2.2.61: 409). 204 otherwise on both. |
| Computes | `GET /v2/computes` | `GET /v3/computes` | changed | no | 3.0.6 answers `[]` for a `--local` server (the local compute is not listed), where 2.2 lists `local`. v3 adds `capabilities` and usage percentages. |
| Computes | `GET /v2/computes/{id}` | `GET /v3/computes/{id}` | changed | no | `GET /v3/computes/local` answers 500 `Database error detected` on 3.0.6. Not ported: `gns3_compute` fails on 3.x with a message saying so. |
| Nodes | `GET /v2/projects/{id}/nodes` | `GET /v3/projects/{id}/nodes` | same | yes | Prefix. v3 nodes add `aux`, `aux_type`, `command_line`, `console_auto_start`, `custom_adapters`, `first_port_name`, `height`, `width`, `label`, `locked`, `node_directory`, `port_name_format`, `port_segment_size`. |
| Nodes | `GET /v2/projects/{id}/nodes/{node}` | `GET /v3/projects/{id}/nodes/{node}` | same | yes | Prefix. |
| Nodes | `POST /v2/projects/{id}/nodes` | `POST /v3/projects/{id}/nodes` | same | yes | `compute_id`, `name`, `node_type` are required on both (the provider always sends them). 201. The built-in Ethernet switch and hub need Dynamips on a Linux server, as they do on Windows 2.2. |
| Nodes | `POST /v2/projects/{id}/templates/{template}` | `POST /v3/projects/{id}/templates/{template}` | changed | yes | `x` and `y` required on both. 3.0.6 accepts `name` and ignores it (the node is named from the template's `default_name_format`, PC1, PC2, ...); `v3Client.CreateNodeFromTemplate` renames with PUT when the requested name differs. |
| Nodes | `PUT /v2/projects/{id}/nodes/{node}` | `PUT /v3/projects/{id}/nodes/{node}` | same | yes | Prefix. 200 with the node. |
| Nodes | `DELETE /v2/projects/{id}/nodes/{node}` | `DELETE /v3/projects/{id}/nodes/{node}` | same | yes | 204 on both; 404 once gone. |
| Nodes | `POST .../nodes/{node}/start` | `POST .../nodes/{node}/start` | changed | yes | v2 answers 200 with the node; v3 answers 204 with no body. `v3Client.StartNode` reads the node back. |
| Nodes | `POST .../nodes/{node}/stop` | `POST .../nodes/{node}/stop` | changed | yes | As start: 204, node read back. |
| Nodes | `POST .../nodes/{node}/reload` | `POST .../nodes/{node}/reload` | same | yes | The provider never decodes the body (v2 200 node, v3 204). |
| Nodes | `POST .../nodes/{node}/suspend` | `POST .../nodes/{node}/suspend` | same | yes | As reload. |
| Nodes | `POST /v2/projects/{id}/nodes/start` | `POST /v3/projects/{id}/nodes/start` | same | yes | 204 on both. |
| Nodes | `POST /v2/projects/{id}/nodes/stop` | `POST /v3/projects/{id}/nodes/stop` | same | yes | 204 on both. |
| Nodes | `POST /v2/projects/{id}/nodes/suspend` | `POST /v3/projects/{id}/nodes/suspend` | same | yes | 204 on both. |
| Nodes | `POST /v2/projects/{id}/nodes/reload` | `POST /v3/projects/{id}/nodes/reload` | same | yes | 204 on both. |
| Nodes | `GET /v2/projects/{id}/nodes/{node}/files/{path}` | `GET /v3/projects/{id}/nodes/{node}/files/{path}` | same | yes | Raw file content. |
| Nodes | `POST /v2/projects/{id}/nodes/{node}/files/{path}` | `POST /v3/projects/{id}/nodes/{node}/files/{path}` | same | yes | Raw body. |
| Links | `GET /v2/projects/{id}/links` | `GET /v3/projects/{id}/links` | same | yes | Prefix. v3 adds `link_style`. |
| Links | `GET /v2/projects/{id}/links/{link}` | `GET /v3/projects/{id}/links/{link}` | same | yes | Prefix. |
| Links | `POST /v2/projects/{id}/links` | `POST /v3/projects/{id}/links` | same | yes | 201; `nodes` required. |
| Links | `PUT /v2/projects/{id}/links/{link}` | `PUT /v3/projects/{id}/links/{link}` | same | yes | 200 with the link. |
| Links | `DELETE /v2/projects/{id}/links/{link}` | `DELETE /v3/projects/{id}/links/{link}` | same | yes | 204. |
| Links | `POST .../links/{link}/start_capture` | `POST .../links/{link}/capture/start` | changed | yes | Path. 201 with the link on both. |
| Links | `POST .../links/{link}/stop_capture` | `POST .../links/{link}/capture/stop` | changed | yes | Path. v3 answers 204 with no body (v2 201 with the link); `v3Client.StopCapture` reads the link back. |
| Snapshots | `GET /v2/projects/{id}/snapshots` | `GET /v3/projects/{id}/snapshots` | same | yes | No `description` or `filename`. `snapshot_id` is regenerated every time the project is loaded (see api-drift-v3.md); the provider looks a snapshot up by name each time. |
| Snapshots | `POST /v2/projects/{id}/snapshots` | `POST /v3/projects/{id}/snapshots` | changed | yes | 201. 409 `Project must be stopped in order to export it` while a node is started. |
| Snapshots | `POST .../snapshots/{snap}/restore` | `POST .../snapshots/{snap}/restore` | same | yes | 201 with the project on both. |
| Snapshots | `DELETE .../snapshots/{snap}` | `DELETE .../snapshots/{snap}` | same | yes | 204. |
| Drawings | `GET /v2/projects/{id}/drawings/{d}` | `GET /v3/projects/{id}/drawings/{d}` | same | yes | |
| Drawings | `POST /v2/projects/{id}/drawings` | `POST /v3/projects/{id}/drawings` | same | yes | 201. |
| Drawings | `PUT /v2/projects/{id}/drawings/{d}` | `PUT /v3/projects/{id}/drawings/{d}` | changed | yes | v2 answers 201, v3 200 (probed). |
| Drawings | `DELETE /v2/projects/{id}/drawings/{d}` | `DELETE /v3/projects/{id}/drawings/{d}` | same | yes | 204; a locked drawing is 409. |
| Images | `GET /v2/computes/{c}/{emulator}/images` | `GET /v3/images?image_type=...` | changed | yes | The per-compute, per-emulator list is replaced by one controller-wide list. `v3Client.ListImages` sends `image_type` for `emulator` (`dynamips` is `ios`), not `compute_id`, and maps `checksum` to `md5sum` (the algorithm is checked to be md5), `image_size` to `filesize`; `path` is absolute on the server. |
| Images | `POST /v2/computes/{c}/{emulator}/images/{file}` | `POST /v3/images/upload/{image_path}` | changed | yes | 201 with the image. The server detects the type from the content and picks the folder; an existing name is 500, so the resource checks first (`POST /v3/images/qemu/{image_path}` creates an empty qemu disk and is not used). |
| Images | `GET /v2/computes/{c}/docker/images` | `GET /v3/computes/{c}/docker/images` | same | no | Left refused on 3.x: the only answer seen was 409 (no Docker daemon in the container), so the success shape is unknown. The provider never calls it. |
| Auth | (none: HTTP Basic on every request) | `POST /v3/access/users/login` | new | yes | Form body `username`, `password`; 200 `{"access_token", "token_type": "bearer"}`, 401 on bad credentials. Every v3 call except `GET /v3/version` needs `Authorization: Bearer <token>`; a missing or bad token is 401 `Not authenticated`. The client uses `token` as is, or logs in once with `username` and `password`. Default account `admin` / `admin`. |
| Images | (none) | `GET /v3/images` | new | yes | Replaces the per-emulator list; optional `image_type` filter. |
| Images | (none) | `POST /v3/images/upload/{image_path}` | new | yes | Replaces the per-emulator upload. |
| Images | (none) | `GET /v3/images/{image_path}` | new | yes | One image by file name or absolute path; a name in two folders is 500, so the absolute path is used once known. `Client.GetImage`; 2.2 answers `IsNotOnV2`. |
| Images | (none: 2.2 cannot delete) | `DELETE /v3/images/{image_path}` | new | yes | 204; 404; 409 with the templates that use it. `Client.DeleteImage`; 2.2 answers `IsNotOnV2`. `gns3_image` destroy uses it on 3.x. |

## Counts

54 rows: 35 same, 14 changed, 0 removed, 5 new. The two per-emulator image calls, "removed" in the first version of this page, are "changed" now that the v3 client replaces them; computes and the Docker image list are not ported.

## Differences that are not an endpoint

- **Authentication.** v2 uses HTTP Basic on every request when the server has `auth = True`. v3 always needs a JWT. The provider argument `token` is that JWT; with no `token`, `username` and `password` are exchanged for one with `POST /v3/access/users/login` on the first request. The login token is kept for the life of the provider process. 3.0.6 issues tokens that last 24 hours (read from the server: the `exp` claim of a login token is exactly 24 hours after the login, and `gns3server/schemas/config.py` sets `jwt_access_token_expire_minutes: int = 1440`; an administrator can change it). A token that expired, or was never valid, is answered `401 {"message": "Could not validate credentials"}`, which the provider reports as `GNS3 API <method> <endpoint> returned HTTP 401: Could not validate credentials`. With `username` and `password` set, a request answered 401 makes the client log in once more and repeat that request once (the token expired, or the server restarted with a new key); a file upload is not repeated, and a login that fails returns the original 401. A `token` alone is never refreshed, so an expired `token` ends in the 401 above. At the default lifetime an expiry cannot happen inside one `terraform apply`, and each Terraform command starts a new provider process that logs in again.
- **Server on Windows.** `gns3server` 3.x refuses to run on Windows ("Windows is not a supported platform to run the GNS3 server"), so the tests use a Linux container.
- **Emulators.** The 3.0.6 controller creates a node only when its emulator binary exists: VPCS (0.6.1 or later: Debian's 0.5 is refused), Dynamips for the built-in Ethernet switch and hub, uBridge for links.
- **Template images.** A qemu template whose disk image is not on the server is refused by 3.0.6 (`POST /v3/templates` 404 `Image 'vyos-1.4.qcow2' could not be found`); 2.2.61 stores it. The `gns3_template` example, which names a VyOS image, therefore fails on 3.x until the image exists.
- **Typed nodes.** `gns3_ethernet_switch` and `gns3_cloud` are ported (probed and acceptance-tested on 3.0.6, `docs/api-drift-v3.md`, "Typed nodes"). The switch needed the `ethertype` fix: the server fills `0x8100` on every port, which the 2.2 behaviour the resource models leaves unset, and the provider now reads it as unset on non-`qinq` ports and on a `qinq` port that did not set it. The cloud differs in two ways, both handled in the provider with no schema change: a `udp` port is `lport`/`rhost`/`rport`, not `interface`, and ports are numbered by position, so `port_number` must equal its block's position on 3.x. `gns3_nat` and `gns3_qemu` are refused on 3.x with the not-ported error (`TestAccV3NotPorted`): the container cannot create either (no `virbr0` interface, no QEMU), so their 3.x behaviour was not seen.
- **Built-in templates.** Their ids and default symbols differ per release; look them up by name, not by a copied id.

## Not ported yet

Computes (`gns3_compute`), the typed nodes `gns3_nat` and `gns3_qemu`, and the Docker image list: the v3 client or the resource answers them with an error that says so (`IsNotOnV3`). Computes need the local compute to be listed by the server; `gns3_nat` and `gns3_qemu` need a server that can create such a node (a `virbr0` interface; a `qemu-system-*` binary) so that they can be probed first; the Docker list needs a Docker daemon to see its success shape.


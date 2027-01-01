# focus

A home-network screen-time limiter. A small server on the LAN reads the
OpenWrt router once a minute, works out how many minutes each person
actively used each group of websites (Reddit, YouTube, …) across all of
their devices, and compares that with a daily or rolling quota.

**Status: phase 3, enforcement.** Every group starts in shadow mode: focus
measures and shows what it *would* block. A group switched to **enforce**
on the Groups page is blocked on the router for the person's devices once
their quota is used (exact addresses of the group only, never a whole CDN),
and a good practice game (multiplication, flags, capitals or a mix) adds a
few minutes to the day's allowance: on the Today page that is the only way to
lift a block. The approved design is
[docs/DESIGN.md](docs/DESIGN.md), including the decisions taken while
building each phase. The dashboard's **About** page explains the same in plain
words and pictures, with the current settings.

## How it works

```
router (OpenWrt)                       focus server (container on the LAN)
focus-agent snapshot  ── one SSH ──►   collector → attribution → flow deltas
  DHCP leases, ARP,      connection     → raw minutes (SQLite)
  conntrack lines,       per poll       → ledger: activity → union/gap bridging
  AdGuard query log                       → charged minutes → quota → would-be blocks
                                        HTTP API + dashboard (behind forward-auth)
```

1. **Snapshot.** The server keeps one SSH connection to the router and runs
   `focus-agent snapshot <inode> <offset>` each poll (default 60 s). The agent
   prints the DHCP leases, the ARP table, the conntrack lines of LAN/VPN
   clients and the new part of AdGuard Home's query log, with no parsing on
   the router.
2. **Attribution.** Each DNS answer (CNAME chains followed) for a catalogue
   domain marks `(client, address)` as belonging to a group for
   `max(TTL, 15 min)`. If the same client also resolved the address for a
   name outside the catalogue (or a shared front-end name), the address is
   *ambiguous* and its bytes are not counted. The registrable domain of each
   colliding name is remembered (the last 4 per address), shown per group in
   the Collector page's Collisions card, and dropped once the catalogue
   covers it, so adding a missing domain to its group fixes attribution at
   the next poll. A shared address table,
   learned from every client's answers and kept for
   `attribution.shared_retention` (14 days), is the fallback for flows the
   device never looked up itself (VPN DNS, a browser with its own DoH): an
   address that only ever answered one group's strong names, at least
   `attribution.shared_min_sightings` times, counts for that group.
   A *co-hosted* name (`gvt1.com`, Google's download CDN on YouTube's video
   caches) teaches the shared table the group's addresses without making
   them ambiguous, and the device that looked it up is not charged.
3. **Bytes.** Download (reply-direction) byte deltas per conntrack flow are
   charged to the device and group of the strong address the flow targets,
   spread over the minutes since the previous poll. Flows to local
   destinations (the router's DNS, LAN-to-LAN) are skipped. AdGuard writes
   its query log in batches, so the bytes of a flow that is not attributed
   yet wait up to `attribution.backfill_window` and are charged to their
   original minutes when the answer arrives.
4. **Activity.** A device-minute is active when its strong-class download
   reaches the group's threshold and it is not exempt. Only minutes inside
   the audio band can be exempt: after a YouTube Music marker lookup, or
   without recent foreground (shared-name) lookups. Video-rate minutes
   always count.
5. **Charging.** A person's minute counts once when any of their devices is
   active; gaps of up to `gap_bridge_min` are bridged.
6. **Quota.** `daily` (limit, reset time in the configured timezone) or
   `rolling` (limit within a window, fixed block, window restarts when the
   block ends). Minutes won in practice games are added to the limit. In shadow mode the result is recorded as a *would-be block*.

**Recognising devices.** A phone or laptop that switches to a new private
Wi-Fi address looks like a new device, so nothing would be counted or
blocked. focus asks devices on the network for the name they announce (one
unicast mDNS question; Apple devices answer, many others do not) and assigns
an unassigned device to a person by itself when it has a private address and
the distinctive name of one of that person's devices, and that device has
been silent for 10 minutes. Anything doubtful stays unassigned: default
names such as "iPhone", another model, the same name on several people's
devices. The Devices page shows such a device as recognised, with a "Not
this device" button that undoes it for good. The rules are in
[docs/DESIGN.md](docs/DESIGN.md#recognising-a-device-with-a-new-address);
`recognition.enabled: false` turns it all off.

**Privacy.** Per-minute usage is stored only for devices assigned to a
person, from the moment they are assigned. Unassigned devices keep only
their identity, the name and model they announce, last sighting and the last
time they used each group (for the Devices page, claiming and recognising);
ignored devices keep only their identity, are never asked for a name, and
lose the one they gave. Which devices sent something in the last 10 minutes
is known in memory only.
The shared address table stores address → group facts only (when an address
answered which group's names, how often), never which device looked it up.
For addresses with a group sighting it also keeps the registrable domains
(for example `devvit.net`) of the last 4 other names they answered, so
collisions can be explained and healed; for every other address it keeps no
names.

Raw per-minute data is kept 30 days and charged minutes and would-be blocks
one year. The **replay** command recomputes past days after a threshold or
catalogue change.

### Code layout

| Path | Role |
| --- | --- |
| `router/focus-agent` | BusyBox `ash` agent (`snapshot` only reads; `apply` sets the blocks) and its tests |
| `cmd/focus` | `serve`, `replay`, `healthcheck`, `version` |
| `internal/domain` | Core types (minutes, groups, quotas, devices) and typed errors |
| `internal/router`, `…/sshlink`, `…/routertest` | Link interface, frame and cursor parsing, SSH implementation, fake |
| `internal/netdata`, `internal/querylog` | Parsers for leases, ARP, conntrack, query log + DNS answers |
| `internal/catalogue`, `attribution`, `flows`, `activity`, `accounting`, `quota` | Pure detection logic, table-tested |
| `internal/mdns` | Asks one device for its name and model (unicast mDNS) |
| `internal/presence` | Which devices sent something in the last 10 minutes |
| `internal/recognise` | When to ask devices, and the rules that recognise one after its address changed |
| `internal/countries` | Countries with capitals and embedded flags ([source and licence](internal/countries/flags/README.md)) |
| `internal/game` | The practice games and their shared round rules (pure) |
| `internal/collector` | Poll loop: snapshot → attribution → raw minutes |
| `internal/ledger` | Recomputes activity, charged minutes and would-be blocks (live and replay) |
| `internal/store` | SQLite (modernc.org/sqlite), migrations, repositories |
| `internal/service` | Application services for the API |
| `internal/httpapi` | Handlers, DTOs, trusted-proxy auth, error mapping |
| `internal/webui` | Embedded dashboard |
| `web/` | React + TypeScript + Vite + shadcn/ui + TanStack Query dashboard |

## How a block ends

- The quota's own end: the next reset of a daily quota, or the end of a
  rolling block.
- Earned minutes: a practice game adds up to the group's reward minutes
  (default 5, for at most the group's rewarded games per day, default 5) to
  the allowance of the day. They are used up only by counted minutes, like
  regular time; then the block returns. What is left ends at the reset. The Practice page offers Multiplication,
  Flags, Capitals and Mixed. A game has three rounds of six questions, each
  round harder and every question with a clock. A right first answer gives 50
  points and up to 50 for speed; 40, 50, 60, 70 and 85% of the points give
  one to five stars, and each star is a fifth of the reward, rounded up to whole minutes. This is the only
  way to lift a block from the Today page.
- An admin switches the group to shadow on the Groups page. A change to the
  group's quota or to the person's devices is also evaluated at once and can
  lift a block.
- The server is down: the router's elements expire within three poll
  intervals.

## Configuration

One YAML file ([deploy/config.example.yaml](deploy/config.example.yaml)) plus
environment overrides. Unknown keys and invalid values stop the server with a
message naming the field.

| YAML key | Environment | Default | Notes |
| --- | --- | --- | --- |
| `listen` | `FOCUS_LISTEN` | `:8080` | |
| `database` | `FOCUS_DATABASE` | `/data/focus.db` | SQLite file; WAL mode |
| `timezone` | `FOCUS_TIMEZONE` | `UTC` | Daily resets and dashboard days |
| `poll_interval` | `FOCUS_POLL_INTERVAL` | `60s` | 20 s to 120 s |
| `router.host` | `FOCUS_ROUTER_HOST` | required | |
| `router.port` | `FOCUS_ROUTER_PORT` | `22` | |
| `router.user` | `FOCUS_ROUTER_USER` | `focus` | `root` on stock OpenWrt dropbear |
| `router.key_file` | `FOCUS_ROUTER_KEY_FILE` | required | Unencrypted private key file (mount as a secret) |
| `router.known_host_key` | `FOCUS_ROUTER_KNOWN_HOST_KEY` | required | Router host key, `ssh-ed25519 AAAA…`; pinned |
| `router.timeout` | `FOCUS_ROUTER_TIMEOUT` | `30s` | Handshake and per-snapshot limit |
| `networks.clients` | `FOCUS_CLIENT_CIDRS` | required | Comma-separated in the environment |
| `networks.wireguard` | `FOCUS_WIREGUARD_CIDRS` | none | Peers identified by tunnel IP |
| `networks.local` | `FOCUS_LOCAL_CIDRS` | none | Extra destinations that never leave the network (e.g. the router address); flows to them and to the client networks are ignored |
| `proxy.trusted_cidrs` | `FOCUS_PROXY_CIDRS` | required | Peers allowed to send `Remote-User` / `X-Real-Ip` / `X-Forwarded-For` |
| `proxy.admin_users` | `FOCUS_ADMIN_USERS` | empty (everyone) | `Remote-User` names allowed to change people, devices and groups; comma-separated in the environment |
| `attribution.min_hold` | `FOCUS_ATTRIBUTION_MIN_HOLD` | `15m` | 1 min to 2 h |
| `attribution.backfill_window` | `FOCUS_BACKFILL_WINDOW` | `15m` | 0 (off) to 20 min; how long an unattributed flow's bytes wait for a late DNS answer. Must stay below the 60 min recompute window |
| `attribution.backfill_max_flows` | `FOCUS_BACKFILL_MAX_FLOWS` | `20000` | 100 to 1 000 000 flows waiting for an answer; drops are on the Collector page |
| `attribution.shared_fallback` | `FOCUS_SHARED_FALLBACK` | `true` | Attribute flows without the device's own DNS answer through the shared address table. `false` keeps attribution per device only (the table is still learned and shown) |
| `attribution.shared_retention` | `FOCUS_SHARED_RETENTION` | `336h` | 1 h to 720 h (30 days); how long a sighting counts and is kept |
| `attribution.shared_min_sightings` | `FOCUS_SHARED_MIN_SIGHTINGS` | `2` | 1 to 1000 strong sightings before an address is used |
| `attribution.shared_max_entries` | `FOCUS_SHARED_MAX_ENTRIES` | `200000` | 1000 to 2 000 000 addresses; drops are on the Collector page |
| `enforcement.min_sightings` | `FOCUS_BLOCK_MIN_SIGHTINGS` | `3` | 1 to 1000 strong-name answers (co-hosted ones do not count) an address needs in the shared table, with nothing else, before it may be blocked |
| `recognition.enabled` | `FOCUS_RECOGNITION` | `true` | Ask Wi-Fi devices for their name and recognise one that came back with a new private address. Needs UDP from the container to port 5353 of the devices; no answer is normal |
| `notifier.url` | `FOCUS_NOTIFIER_URL` | empty | Reserved for warnings; unused |
| (flag `-config`) | `FOCUS_CONFIG` | none | Path of the YAML file |

Groups, domains, thresholds and quotas live in the database and are edited
on the dashboard's **Groups** page. The first start seeds Reddit and YouTube
from the design.

### Authentication

The dashboard runs behind a reverse proxy with forward-auth. focus trusts
`Remote-User`, `X-Real-Ip` and `X-Forwarded-For` only when the TCP peer is
inside `proxy.trusted_cidrs`; every other request to the API or dashboard
gets 401. `/healthz` and `/readyz` stay open. The client address is the one
the proxy determined, `X-Real-Ip` (so a proxy that trusts a CDN's forwarded
headers reports the real client, not the CDN edge); without it, the
right-most `X-Forwarded-For` entry that is not a trusted proxy. The proxy must
set `X-Real-Ip` itself (Traefik does) rather than pass a client's value
through. The client address powers "this is my device" (address → MAC via
the latest leases and ARP table). Writes require
`Content-Type: application/json` and are refused when the browser marks them
cross-site.

Only users in `proxy.admin_users` may change people, devices and groups (403
for anyone else). Anyone signed in may play practice rounds.
An empty list lets every authenticated user change everything, as before;
the server logs a warning then. Set it before a limited person gets
dashboard access, or they can switch their group to shadow.

## Router agent

The router configuration is managed elsewhere; whoever manages it installs
the agent. focus changes nothing on the router but its own nft table
`inet focus`, and only for groups in enforce mode.

1. Install `router/focus-agent` as `/usr/libexec/focus-agent` (root, 0755).
   Check the paths at the top of the script (`/tmp/dhcp.leases`,
   `/proc/net/arp`, `/proc/net/nf_conntrack`,
   `/opt/adguardhome/data/querylog.json`) and the LAN pattern
   (`src=192.168.` or `src=10.`); the `FOCUS_*` overrides there are for tests
   only and the SSH server must not accept client environment variables
   (dropbear never does).
2. Requirements: `nf_conntrack_acct=1`, flow offloading off, BusyBox with
   `ls -i -n -L`, `grep -E`, `dd` (with seek), `tail -c`, `head -c`, `mktemp`,
   `awk`, `wc`, `ln -s`, `readlink` (all in OpenWrt's default BusyBox).
   Reads `/proc/net/nf_conntrack`, so it runs as root. For blocking: `nft`
   and `ip` (both in OpenWrt 22.03 and later with fw4) and the
   `nft_reject_inet` module (loaded by fw4). No package to install, no cron,
   no daemon, no fw4 change. An older agent keeps working for snapshots;
   the dashboard then reports blocking as unavailable.
3. Add the server's public key to `/etc/dropbear/authorized_keys` with a
   forced command:

   ```
   command="/usr/libexec/focus-agent",no-pty,no-port-forwarding,no-agent-forwarding,no-X11-forwarding ssh-ed25519 AAAA… focus
   ```

4. Pin the router's host key in the focus config
   (`dropbearkey -y -f /etc/dropbear/dropbear_ed25519_host_key` on the
   router, or `ssh-keyscan -t ed25519 <router>`).
5. Check it: `ssh -i focus_router_key root@<router> snapshot 0 0 | head`
   prints `@@focus-snapshot 1`, and
   `printf 'focus-apply 1\nend\n' | ssh -i focus_router_key root@<router> apply`
   prints `applied 0 0` (it deletes the focus table, which does not exist
   yet). Any other command exits 2.

Cost per poll: one `grep` over ~2–3k conntrack lines and a few hundred KB of
query log at most (capped at 8 MiB per call). While a block is active, one
apply per poll interval (one awk and one `nft -f`) and, per forwarded upload
packet, one set lookup; with no block the table does not exist.

Inspect or clear blocks on the router (root):

```
nft list table inet focus        # current elements and their expiry
nft delete table inet focus      # lift every block now (the server re-applies
                                 # at its next sync unless the group is shadow)
```

Rollback: switch every group to shadow (the next sync deletes the table),
or stop the server (elements expire within three poll intervals), or reboot
the router.

## Local development

Requirements: Go (toolchain from `go.mod`), Node 24, `shellcheck`; BusyBox
optional.

```sh
go test -race ./...                         # Go unit and integration tests
go vet ./... && go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
router/test/run.sh                          # agent tests with /bin/sh
TEST_SHELL=busybox router/test/run.sh       # with BusyBox ash and applets
cd web && npm ci && npm run typecheck && npm run lint && npm test
```

Run the server against a config whose `proxy.trusted_cidrs` includes
`127.0.0.1/32`, then start the dashboard dev server; it proxies `/api` and
adds `Remote-User: dev` and `X-Forwarded-For` (override with
`FOCUS_DEV_USER` / `FOCUS_DEV_CLIENT_IP`):

```sh
go run ./cmd/focus serve -config config.yaml
cd web && npm run dev
```

`npm run build` writes the dashboard into `internal/webui/dist`, which the
Go binary embeds. Without it the binary serves the API and answers 503 for
dashboard pages.

## Build and publish

Images are built only by GitHub Actions ([.github/workflows/ci.yml](.github/workflows/ci.yml)):

- Every pull request runs Go format/vet/staticcheck/race tests/govulncheck,
  the dashboard typecheck/lint/tests/build, the agent tests under dash and
  BusyBox, and builds and scans (Trivy) the image without publishing.
- Pushes to `main` and `v*` tags publish `ghcr.io/mrredsun/focus` (private)
  for amd64 and arm64 after all checks pass, tagged `sha-<commit>`, `vX.Y.Z`
  for tags, and the alias `main`. There is no `latest`.

The image is a static binary on distroless, running as UID 65532, with the
database in the `/data` volume.

## Deploy (Docker Compose)

[deploy/compose.yaml](deploy/compose.yaml) is the reference deployment.

1. Copy `deploy/compose.yaml` and `deploy/config.example.yaml` (as
   `config.yaml`) to the host and edit the config.
2. Put the router private key in `secrets/focus_router_key`, readable by UID
   65532 (`chown 65532 secrets/focus_router_key; chmod 0400 …`).
3. Attach the service to the reverse proxy's network (`proxy` in the
   example) and route the dashboard through forward-auth; do not publish the
   port.
4. `FOCUS_IMAGE=ghcr.io/mrredsun/focus:sha-<commit>@sha256:<digest> docker compose up -d`

Operations:

- **Health:** `docker compose ps` (container health check runs
  `focus healthcheck`), `/healthz` (process up), `/readyz` (database
  reachable and the last successful poll younger than three intervals).
  The **Collector** page shows the last error, durations, new-flow counts
  and parse errors.
- **Logs:** `docker compose logs -f focus` (JSON lines).
- **Replay** after changing thresholds or the catalogue:
  `docker compose exec focus focus replay -config /etc/focus/config.yaml -from 2026-12-01 -to 2026-12-21`
  (local dates, at most 31 days; raw data is kept 30 days).
- **Backup:** `docker compose stop focus`, copy the `focus-data` volume
  (`focus.db` plus any `-wal`/`-shm` files), `docker compose start focus`.
- **Upgrade:** set `FOCUS_IMAGE` to the new commit tag and digest,
  `docker compose up -d`. Migrations run at start.
- **Rollback:** set `FOCUS_IMAGE` back to the previous digest. A build
  refuses to open a database migrated by a newer build; restore the backup
  taken before the upgrade in that case.

Ownership: the owner operates the deployment and the router; this repository
owns the server, dashboard and agent script.

## Known gaps

From the design, not solved:

- Mobile data without the VPN is invisible.
- The guest Wi-Fi gives a phone a different private MAC; claim it as another
  device.
- A browser with its own DoH provider (or a VPN's DNS) bypasses AdGuard; its
  traffic counts only through the shared address table, i.e. when other
  devices resolved the same addresses and they are exclusive to one group.
  History shows how much of each day came from the shared list.
- Flows that start and end between two polls are missed (watch "new flows"
  on the Collector page and shorten the interval if needed).
- Shared front-end addresses (Google) never count bytes; YouTube relies on
  `googlevideo.com`.
- The attribution table lives in memory; after a restart the collector
  re-reads the last 1 MiB of the query log to rebuild it.
- Bytes waiting for a late DNS answer live in memory; a restart loses them
  (nothing is double counted). Bytes older than `backfill_window` when the
  answer arrives are not counted.
- A device with a rotated private Wi-Fi address is recognised only if it
  answers mDNS, before and after the change, with a distinctive name; else
  claim it. Until it is recognised (at least 10 minutes after its old address
  went silent) its usage is not counted.
- Blocking reaches only addresses exclusive to the group: a service reached
  through shared CDN or front-end addresses, a device with a new address that
  is not recognised, IPv6, and traffic that never crosses the router (mobile
  data, a full-tunnel VPN) are not blocked. See DESIGN, "Known bypasses".

Residual risks: the dashboard trusts the proxy's identity completely (without
`proxy.admin_users`, every authenticated user can edit groups and devices
and so switch a group to shadow); a race between AdGuard's log
rotation and a snapshot can skip or repeat a few query-log lines.

# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Router agent `focus-agent snapshot <inode> <offset>` (BusyBox `ash`):
  leases, ARP, LAN/VPN conntrack lines and the query log tail with rotation
  handling and an 8 MiB cap; tests under dash and BusyBox.
- Server (shadow mode): one persistent SSH connection to the router with a
  pinned host key and reconnect backoff; parsers for the snapshot frame,
  leases, ARP, conntrack and AdGuard query log (DNS answers, CNAME chains).
- Detection: domain catalogue (strong, shared, exempt-marker classes),
  per-client address attribution with expiry and the collision rule, flow
  byte deltas spread over minutes, active device-minutes with exempt mode
  (YouTube Music, background audio), union per person and gap bridging.
- Quotas: `daily` (reset time and timezone) and `rolling` (window, limit,
  block, window restarts at block end); would-be blocks are recorded, nothing
  is enforced.
- SQLite store with migrations and retention (raw 30 days, charged 1 year);
  `focus replay` recomputes past days after settings change.
- HTTP API with trusted-proxy authentication (`Remote-User`,
  `X-Forwarded-For`), "this is my device" claiming, `/healthz` and `/readyz`.
- Dashboard: Today, History (calibration), Devices, Groups and Collector
  pages.
- Multi-stage Dockerfile (distroless, non-root), Docker Compose example and
  GitHub Actions CI publishing a private image to GHCR.
- Late DNS attribution: the bytes of a flow that is still unattributed are
  kept per minute for `attribution.backfill_window` (default 15 min, at most
  20 min; `attribution.backfill_max_flows` caps the flows) and charged to
  their original minutes when AdGuard's batched query log delivers the
  answer, also for flows already gone from conntrack. Pending flows,
  backfilled bytes and dropped flows are on the Collector page.
- `networks.local`: flows to destinations inside the client networks or
  this list (DNS to the router, LAN-to-LAN) are ignored before accounting.
- Devices can be ignored from the Devices page: only their identity is kept.

### Changed

- Per-minute usage is stored only for devices assigned to a person, from
  the moment they are assigned (no history). Unassigned devices keep only
  their identity, last sighting and the last time they used each group;
  unassigning a device deletes its per-minute usage. Migration 0002 deletes
  the usage already stored for unassigned devices, keeping that summary.

### Fixed

- Short connections whose DNS answer reached the query log after the
  connection's bytes were never counted.

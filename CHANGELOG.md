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

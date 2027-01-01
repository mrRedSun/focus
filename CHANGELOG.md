# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- Minutes won in a practice game are added to the day's allowance and are
  used up only by counted minutes. They no longer run out on a clock, and
  several wins add up until the daily reset. The Today page shows, for
  example, "30 min of 34 min, 4 earned". Minutes counted during a block do not
  use up a later win. Wins of the day of the upgrade count, so unused ones
  come back. A star's part of the reward is rounded up to whole minutes.
  API: `quota` has `earned_min`, `allowance_min` and `limit_used`; the
  enforcement status `excepted`, `exception` and the `grant` of an answer are
  gone, and rewards are in minutes. Migration 0011 rebuilds the `grants`
  table, so rolling back to an earlier build needs the database backup taken
  before the upgrade.
- Practice games are shorter and their difficulty rises more gently: 18
  questions instead of 30, little-known countries spread over the last two
  stages (none in the first), look-alike flags only for flags already known,
  and no product of two two-digit numbers (132 products became 77). Flags now
  give 7 seconds and capitals 8 in every stage. A game in progress during the
  upgrade keeps its questions and can be finished.
- A practice round is now three stages of six questions of rising
  difficulty, with a time limit for each question. Right and fast first
  answers give points; 40 to 85% of them give one to five stars, each a fifth
  of the group's reward. Below that nothing is earned, and the round does not
  count towards the day's rewarded rounds. A round that is open
  during the upgrade is abandoned.
- The Practice page offers four games: Multiplication, Flags, Capitals and
  Mixed. It shows how much of each is mastered, opens with the last one played
  (or the one in the address, `/practice?game=flags`) and continues a game in
  progress. Flags and capitals are answered with one tap or the keys 1 to 4.
  What the player knows is shown by region.
- The Today page, the Groups page and the About page say that a game earns up
  to the group's minutes, because the score decides.
- Practice is an animated arcade game: every question is a wall
  that comes closer as its clock runs down, points fill a bar with the stars,
  a combo makes the scene stronger, and the result counts up the earned
  minutes. Sound effects can be switched on. Reduced motion is respected. The
  mastery view covers the products of all three stages.
- A won round now gives new groups 5 minutes instead of 3 (the seeded groups
  and the Groups form too). Existing groups keep their value; change it on
  the Groups page.

### Removed

- "Unblock for today" and `POST /api/unblocks`: it made skipping a block too
  easy. On the Today page, earning minutes with a practice round is now the
  only way to lift a block. Migration 0009 drops the `unblocks` table, so
  rolling back to an earlier build needs the database backup taken before
  the upgrade.

### Added

- Practice rounds of flags, capitals and mixed questions in the API: four
  options per question, statistics per country, and the same break as for
  multiplication. `GET /api/games` lists the games with the progress in each.
  The `expected` answer in
  the API is now a string. The flags come from flag-icons 7.9.0 (MIT).
- An About page in the dashboard explains how focus works: the path from a
  device to a counted minute, which server is which website, what counts as a
  minute, who is who, blocking, and what to check when something is not
  counted. It shows the current groups, thresholds, devices and known
  addresses. Its sections can be linked (`/about#blocking`).
- A device that comes back with a new private Wi-Fi address is recognised
  and assigned to its owner by itself. focus asks assigned devices, and
  unassigned ones that use a group, for the name they announce (unicast mDNS)
  and matches a distinctive name once the old address has been silent for 10
  minutes; when in doubt the device stays unassigned. The Devices page says
  what a device was recognised as and has a "Not this device" button, which
  undoes it and rules it out for that address. A device a person unassigned
  is never assigned automatically. `recognition.enabled: false`
  (`FOCUS_RECOGNITION`) turns it off. Migration 0010 adds the columns, so
  rolling back to an earlier build needs the database backup taken before
  the upgrade.
- The Devices page shows the name a device announces when it has no label or
  hostname. The name and model are also kept for unassigned devices; ignoring
  a device erases them.
- Enforcement (phase 3). Per group mode `shadow` (default; existing groups
  are migrated to it) or `enforce`, on the Groups page. An enforced group's
  block is applied on the router for the person's assigned devices until the
  quota's own block end: router agent `apply` (strict stdin grammar, one
  `nft -f` transaction, own table `inet focus` just before fw4, reject with
  TCP reset or ICMP, element lifetimes of at most three poll intervals, so
  blocks lift by themselves when the server stops). Only exact addresses
  the shared table attributes to the group alone with at least
  `enforcement.min_sightings` (default 3) strong sightings are blocked;
  co-hosted names do not count. Applies use their own SSH connection; an
  old agent is reported as unavailable and collection goes on.
- Today shows the router's real state of a block (applied with its
  addresses, pending, failed with the error, unavailable). History shows
  router-confirmed blocks next to would-be blocks; the Collector page shows
  the latest apply.
- Earn minutes: a blocked card offers "Earn 5 minutes" (the group's reward),
  a 10-question
  multiplication round (3×3 to 12×12, keypad and keyboard, no timer; missed
  questions come back). The server picks the questions (favouring facts
  often wrong or slow, per person, commuted pairs together), checks every
  answer and decides the win; one round at a time, rounds expire, replays
  are refused. A rewarded win lifts the block for the group's reward
  minutes (default 5, at most the rewarded rounds per day, default 5) as an
  exception, never past the reset, with a countdown on the card. The
  Practice page shows a mastery grid.
- `proxy.admin_users`: only these dashboard users may change people,
  devices and groups (empty keeps today's behaviour, with a warning).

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
- Shared address table: address → group facts learned from every client's
  DNS answers (never which device looked an address up), kept in SQLite
  (migration 0003) for `attribution.shared_retention` (default 14 days) and
  bounded by `attribution.shared_max_entries` (default 200 000). A flow the
  device's own answers do not explain is attributed through it when the
  address is exclusive to one group (at least
  `attribution.shared_min_sightings` strong sightings, default 2, and no
  other name, group or shared-class name within the retention), including
  pending flows waiting for a late answer. The device's own result always
  wins; `attribution.shared_fallback: false` turns the fallback off.
  Per-minute usage stores the bytes attributed this way (`shared_bytes`);
  History shows their share per day and group, and the Collector page shows
  the table per group, drops and bytes attributed through it.

### Changed

- Per-minute usage is stored only for devices assigned to a person, from
  the moment they are assigned (no history). Unassigned devices keep only
  their identity, last sighting and the last time they used each group;
  unassigning a device deletes its per-minute usage. Migration 0002 deletes
  the usage already stored for unassigned devices, keeping that summary.

### Fixed

- YouTube on a device whose DNS the router cannot see (its own VPN DNS) was
  not counted: another client's `rrN---sn-*.gvt1.com` lookups (Google's
  download CDN, on the same cache servers as `googlevideo.com`) made
  YouTube's cache addresses ambiguous in the shared address table, and
  addresses only seen through `gvt1.com` were unknown to YouTube. A new
  domain class, `cohosted`, teaches the shared table the group's addresses
  without a collision, while a device whose own lookup was for the
  co-hosted name is not charged. The YouTube seed has `gvt1.com` as
  cohosted; migration 0006 allows the class and adds it to an existing group
  named "YouTube". Stored `gvt1.com` collisions heal at the first poll;
  collisions stored without a cause still expire after the retention.
- A Reddit session counted 0 minutes: `webview.devvit.net` (Reddit's
  developer platform, loaded inside Reddit) answers Reddit's own Fastly
  addresses, so every lookup of it made them ambiguous, per device and in
  the shared address table for 14 days. The Reddit seed now has
  `devvit.net`, `redditblog.com`, `reddithelp.com` and `redditgifts.com`
  (Reddit names that resolve straight to those addresses without a CNAME);
  migration 0005 adds them to an existing group named "Reddit".
- Collisions explain and heal themselves: the registrable domain of each
  colliding name is kept per address (the last 4, per device in memory and
  in the shared address table, migration 0004). When the catalogue changes,
  collisions whose cause is now a strong name of a group become sightings of
  that group in both tables, and live flows stuck as ambiguous are judged
  again, so adding the missing domain takes effect at the next poll instead
  of after 14 days. Collisions stored before this release have no cause and
  expire as before. Adding a strong name no longer makes the shared table
  forget the group's sightings (removing one still does).
- The Collector page has a Collisions card (per group: the colliding
  domains, how many of the group's addresses each answered, last seen), and
  History shows the ambiguous data next to the ambiguous minutes.
- "This device" says plainly when the request came from outside the client
  networks (the device does not use the home DNS: VPN DNS, browser secure
  DNS, iCloud Private Relay), instead of reporting the address as missing
  from the router's leases; claiming from such an address is refused with
  the same reason.
- The viewer's address is taken from the trusted proxy's `X-Real-Ip` when
  it sends one: behind a CDN the proxy trusts, focus showed the CDN edge
  (the right-most `X-Forwarded-For` entry) instead of the client.
- Short connections whose DNS answer reached the query log after the
  connection's bytes were never counted.

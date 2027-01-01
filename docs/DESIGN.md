# focus — design

A home-network screen-time limiter. It measures how long a person actively
uses a group of websites (for example "Reddit" or "YouTube") across all of
their devices, and blocks that group for the person once the quota is used.
It runs on a small server on the LAN; the home router (OpenWrt) only reports
data and applies blocks.

Status: design approved by the owner on 2026-12-21. Phase 1 (shadow mode)
shipped; phase 3 (enforcement) is being built. Every group stays in shadow
mode until the owner switches it to enforce.

## Owner decisions

- Quota model is configurable per group, choosing between:
  - **daily**: N minutes per day, the day resets at a configurable local time
    (default 04:00); once used up, the group stays blocked until the reset.
  - **rolling**: N minutes within any rolling window W; once used up, the
    group is blocked for a fixed duration B.
- A won practice game increases the day's allowance and is spent like
  regular time that day; it does not start a timer (2027-01-01).
- Websites are organised in **groups**. Each group has its own limit and
  model. The first groups are "Reddit" and "YouTube".
- **YouTube Music and background audio do not count.** Watching YouTube on
  the phone (the YouTube app, m.youtube.com) does count.
- People ("humans") own devices; all of a person's devices share each
  group's quota. Minutes are counted once per person, even when two of their
  devices are active in the same minute. v1 has one person with a phone
  and a few laptops.
- **Near-zero impact on the router.** No packet inspection, no NFQUEUE, no
  per-packet userspace work, no new daemons on the router, no change to the
  DNS path. All computation happens on the server. (Enforcement adds at most
  one kernel set lookup per forwarded client packet while a block is
  active; see Enforcement.)

## Facts about the router this design relies on

- OpenWrt 25.12, 4 cores, ~1 GB RAM, BusyBox `ash`, `ucode`; no Python.
- IPv4 only on the LAN (no IPv6, AAAA answers filtered).
- Flow offloading is **off** and `nf_conntrack_acct` is **on**, so
  `/proc/net/nf_conntrack` has accurate per-direction byte counters for
  every connection (~2–3k entries at home).
- AdGuard Home on port 53 is the LAN resolver. It writes a JSON-lines query
  log (`querylog.json`, rotated) with: time `T`, client IP `IP`, question
  `QH`/`QT`, and the raw DNS answer `Answer` (base64 wire format), plus
  `Upstream`, `Result`, `Elapsed`, `Cached`.
- iCloud Private Relay is disabled at the network (AdGuard NXDOMAINs
  `mask.icloud.com`), so Apple devices use AdGuard.
- WireGuard peers on the WireGuard subnet resolve through the router too,
  so a phone or laptop on the VPN is covered away from home.
- The router config is managed as code elsewhere; router changes for focus
  are made there, not by this service.

## Architecture

```
 router (OpenWrt)                         focus server (LXC on the LAN)
 ┌──────────────────────────┐   ssh, one  ┌──────────────────────────────────┐
 │ focus-agent (ash script, │  persistent │ collector ─► attribution ─►       │
 │  forced-command key)     │◄──connection│   activity ─► accounting ─►       │
 │  snapshot  (read-only)   │   per 60 s  │   policy/enforcement planner      │
 │  apply     (nft only)    │  + one for  │ SQLite · HTTP API · web dashboard │
 │                          │   applies   │                                   │
 │ AdGuard Home, nftables   │             │ notifier client (warnings)        │
 └──────────────────────────┘             └──────────────────────────────────┘
```

The server holds one SSH connection to the router (ControlMaster-style, so
there is no handshake per poll). The key on the router is restricted with
`command="/usr/libexec/focus-agent"`, `no-pty`, `no-port-forwarding`, and the
agent only accepts its fixed sub-commands.

### Router agent contract

`focus-agent snapshot <querylog-inode> <querylog-offset>` prints one framed
document (sections separated by marker lines, so the router does no JSON
encoding):

- `now` — router epoch seconds.
- `leases` — `/tmp/dhcp.leases` verbatim.
- `arp` — `/proc/net/arp` verbatim.
- `conntrack` — lines of `/proc/net/nf_conntrack` whose original source is a
  LAN/VPN address (filtered with `grep`, no parsing on the router).
- `querylog` — current file inode and size, then the bytes of
  `querylog.json` from the given offset (capped at 8 MiB per call). If the
  inode differs from the one passed in, it starts from offset 0 of the new
  file and first sends the unread tail of `querylog.json.1`.

`focus-agent apply` reads the full desired block state on stdin and applies
it in one nft transaction (see Enforcement). It is idempotent and keeps no
state but a lock and a work directory in `/tmp/focus/` (tmpfs). The nft
table lives only in the kernel, so a router reboot clears every block
(fails open).

Cost estimate per poll: reading ~2.5k conntrack lines, a few hundred KB of
query log at most, one `grep`. Expected well under 0.1 % of one core.

## Detection

### 1. Domain catalogue

Each group lists domain suffixes with a **class**:

- `strong` — the addresses these names resolve to serve (almost) only this
  service. Bytes to them count as usage. Examples: `googlevideo.com`
  (YouTube media), `reddit.com`, `redd.it`, `redditmedia.com`,
  `redditstatic.com`, `reddit.map.fastly.net`.
- `shared` — names on shared front-ends (Google's front-end servers also
  serve Gmail and Search). Their lookups are presence signals only; bytes to
  their addresses are never counted. Examples: `youtube.com`, `m.youtube.com`,
  `youtu.be`, `ytimg.com`, `youtubei.googleapis.com`,
  `youtube-nocookie.com`.
- `exempt-marker` — names whose recent lookup marks the device as using an
  exempt mode. Example: `music.youtube.com` (YouTube Music).
- `cohosted` — another service served from this group's own strong
  addresses. Its answers teach the shared address table that an address
  belongs to the group and never make it ambiguous, but bytes of the device
  that looked it up are not counted. Example: `gvt1.com` (Google's download
  CDN for Chrome and Play, on YouTube's video caches). See "Co-hosted
  domains" under the phase 1 decisions.

CNAME chains in answers are followed, so `www.reddit.com` → 
`reddit.map.fastly.net` → A records are all attributed to Reddit.

### 2. Address attribution (per device)

From each new query-log line: decode the answer; for every A record whose
question or CNAME chain matches a catalogue domain, record
`(client IP, address) → (group, class, expires)`. Expiry is
`max(TTL, 15 min)` after the last time the address was seen for that client,
because connections outlive DNS TTLs.

**Collision rule:** if the same client resolved the same address for a
domain outside the catalogue within the same window (common on Fastly),
that address is marked ambiguous for that client and its bytes are not
counted. Collisions are counted and shown on the dashboard so the
catalogue can be tuned, with the domain that caused them (see "Collision
causes" under the phase 1 decisions).

### 2b. Shared address table (fallback)

Per-device attribution misses devices whose DNS does not go through AdGuard
(a work laptop's VPN DNS, a browser with its own DoH): their flows go
direct to the same addresses, but the device never looked them up. A shared,
long-lived address table fills the gap, and later feeds address-based
blocking (phase 3).

- **Learned from every client's answers**, including unassigned and ignored
  devices (answers AdGuard filtered are skipped). The table holds only
  address → group facts and **never records which device looked an address
  up**; for addresses without a group sighting it keeps only the address and
  the last time it answered a name outside the catalogue (no name).
- Per address and group: first seen, last seen and a sighting count; only
  strong-class and cohosted names add group sightings. Per address: the last time it
  answered a name outside the catalogue or an exempt-marker name ("other"),
  and the last time it answered a shared-class name of any group.
- Per address, the registrable domains of the names behind its other and
  shared sightings (see "Collision causes" below); stored only for
  addresses with a group sighting.
- An address is **exclusive** for group G when, within
  `attribution.shared_retention` (default 14 days) of the flow, it has a G
  sighting, at least `attribution.shared_min_sightings` (default 2) G
  sightings, no sighting for another group and no other or shared-class
  sighting. Otherwise it is **ambiguous** (if it has any strong sighting) or
  unknown.
- **Fallback:** a flow whose per-device lookup is Unknown is looked up in
  the shared table at the same time the per-device lookup used (now, or a
  pending flow's first-seen time), when `attribution.shared_fallback` is on
  (default). Only exclusive addresses classify a flow. The result carries
  its source (client or shared); the device's own result always wins.
- Bytes attributed this way are strong bytes like any other, and are also
  stored per minute as `shared_bytes` (a subset of `bytes`) so calibration
  can tell them apart.
- The table is kept in SQLite, written once per poll in the poll
  transaction (only changed addresses), pruned by the retention and bounded
  by `attribution.shared_max_entries` (default 200 000, drops counted).

### 3. Byte accounting

Each poll parses the conntrack lines (`src`, `dst`, `sport`, `dport`,
`proto`, reply-direction `bytes`). A flow is keyed by its 5-tuple plus the
conntrack entry's identity (the tuple is enough in practice; a tuple seen with
fewer bytes than last time is treated as a new flow). The delta of reply bytes
(downloaded by the device) since the previous poll is charged to the
`(device, group)` whose strong address the flow targets. Flows that existed
and ended between two polls are missed; the dashboard shows the miss estimate
(new flows seen per poll) so the poll interval can be tuned (default 60 s,
allowed 20–120 s).

### 4. Active minutes

A device-minute is **active** for a group when, in that minute:

- downloaded strong-class bytes ≥ `active_bytes_per_min` (group setting,
  initial default 300 KB), **and**
- the device is not in an exempt mode (below).

Exempt mode (YouTube Music / background audio), evaluated per device-minute.
Bitrate decides: only minutes inside the audio band (strong bytes ≤
`audio_max_bytes_per_min`, initial 2 MB; the band is off when 0) can be
exempt, and they are when

- an `exempt-marker` name (`music.youtube.com`) was looked up by the device
  within `exempt_marker_window` (default 10 min). Shared-class lookups are
  ignored in this case: the YouTube Music app itself keeps looking up
  `youtubei.googleapis.com` and `*.ytimg.com` (album art) while it plays;
  **or**
- without a recent marker, no shared-class lookup for the group happened in
  the last `foreground_window` (default 3 min). Video in the foreground keeps
  looking up thumbnails and API names, audio in the background does not.

Video above the audio band always counts, marker or not. (Revised during
phase 1 from "marker AND no shared lookup in the same minute", which would
never hold while the music app runs.)

Both thresholds are calibrated in shadow mode; the rule set is data, not
code, so it can be tuned per group.

### 5. Sessions and person-minutes

- Per person and group, a minute is active if any of the person's devices
  is active (union, not sum).
- **Gap bridging:** a gap of up to `gap_bridge_min` inactive minutes
  (default 2) between two active minutes is charged too (reading a long
  thread, a short pause). Longer gaps end the session and are not charged.
- Charged minutes are stored per `(person, group, minute)`; quota usage is a
  count over that table.

### 6. Calibration (shadow mode)

Phase 1 never blocks. The dashboard shows per day and per group: charged
minutes, raw active device-minutes, bytes, exempt minutes, ambiguous
addresses, and unassigned devices that hit catalogue domains. The owner
compares daily totals with the devices' own Screen Time numbers; target
error ≤ 10 % before blocking is enabled. A replay command recomputes past
days from the stored raw per-minute data after a threshold change.

## Quotas

Per group (with an optional per-person override later):

- `model: daily` — `limit_min`, `reset_at` (local time, default 04:00,
  timezone configured). Blocked from the moment usage reaches the limit until
  the next reset.
- `model: rolling` — `limit_min`, `window_min`, `block_min`. Usage is the
  charged minutes inside the last `window_min`. When it reaches the limit,
  the group is blocked for `block_min`. When the block ends, the minutes
  that caused it no longer count (the window restarts at the block's end) so
  the person does not get re-blocked immediately.
- Planned, not built yet: warnings through the server notifier at
  configurable thresholds (default 5 min left and when a block starts).

## Enforcement

Phase 3, decided 2026-12-22 (the owner's brief; it replaces the phase 2
sketch, which used an AdGuard filter file, conntrack deletion and a router
cron job).

### What is blocked

- Only groups in mode `enforce` (per group on the Groups page, default
  `shadow`; migration 0007 puts every existing group in shadow, so deploying
  changes nothing until the owner switches a group). Shadow groups keep
  showing would-be blocks.
- Only the person's assigned, not ignored devices, from the moment the
  quota is used until the quota's own block end (the next daily reset, or
  the end of the rolling block).
- Only exact IPv4 addresses: never a CDN or a range. An address is
  **blockable** for group G when, within `attribution.shared_retention`, the
  shared address table attributes it to G alone (no other group, no name
  outside the catalogue, no shared-class name; the same rule as the
  fallback's "exclusive") and it has at least `enforcement.min_sightings`
  (default 3) **strong** sightings. Co-hosted sightings (`gvt1.com`) do not
  count, so an address known only through a co-hosted name is never
  blocked. At most 256 addresses per group, most strong sightings first.
- The shared table learns from every client's answers, including the
  blocked device's own, so it already holds the device's own strong
  answers; using them as a second source would only bypass the minimum
  sightings (Reddit's two Cloudflare addresses seen once must stay
  unblocked).
- No DNS blocking. A device whose DNS focus cannot see (a VPN) is reached
  only by addresses, and an AdGuard refresh reloads every filter list, which
  every win and every return of a block would trigger again.

### Router side

`focus-agent apply` (stdin, strict grammar):

```
focus-apply 1
lan <mac> <destination> <seconds>
wg <tunnel address> <destination> <seconds>
end
```

- MACs lower-case unicast; tunnel addresses private (RFC 1918 or
  100.64/10); destinations dotted quads that are public unicast and not one
  of the router's own addresses (`ip -4 -o addr`); seconds 1 to 900; at most
  4096 elements and 256 KiB; no duplicates; single spaces; nothing after
  `end` (a truncated input has no `end`). Any invalid line rejects the whole
  input and nothing changes (exit 3). Every field is matched against a fixed
  pattern in awk before it is printed into the nft script; nothing from
  stdin reaches a shell. Exit 4: nft or `ip` failed; exit 5: another apply
  holds the lock (a symlink to the holder's PID; a dead holder's lock is
  taken over). Output: `@@focus-apply 1` and `applied <lan> <wg>`.
- The agent writes one nft script and runs `nft -f` once, so the change is
  one transaction:

  ```
  table inet focus
  delete table inet focus
  table inet focus {
  	set lan {
  		type ether_addr . ipv4_addr
  		flags timeout
  		elements = { 02:00:00:00:00:01 . 203.0.113.10 timeout 180s, … }
  	}
  	set wg { type ipv4_addr . ipv4_addr; flags timeout; elements = { … } }
  	chain deny {
  		meta l4proto tcp reject with tcp reset
  		reject with icmp admin-prohibited
  	}
  	chain forward {
  		type filter hook forward priority filter - 1; policy accept;
  		ct direction original ether saddr . ip daddr @lan jump deny
  		ct direction original meta iiftype != ether ip saddr . ip daddr @wg jump deny
  	}
  }
  ```

  With no elements the script is only the first two lines: the table is
  deleted. A set or rule without elements is left out.
- **Own table, base chain just before fw4.** fw4's forward chain has
  priority `filter` with policy drop. A reject in another base chain is
  final, so fw4's accepts cannot undo it, and running first keeps it
  independent of fw4's rules. Matching every packet (not only new
  connections) cuts open connections at their next packet: TCP gets a
  reset, everything else (UDP/QUIC) an ICMP error, so apps fail fast. No
  conntrack tool is needed. Verified in network namespaces
  (`router/test/netns.sh`: a connection opened before the block is reset,
  new TCP gets a reset, UDP an ICMP error, another device and another
  destination are unaffected, an fw4-like `policy drop` table is untouched,
  an element expires by itself, an invalid input leaves the old state).
- **Cost.** `ct direction original` (a field read) skips downloads before
  any lookup; then one hash lookup of (source, destination) per upload
  packet: LAN devices by `ether saddr` (which implies `meta iiftype ether`),
  WireGuard peers by tunnel address. A packet does at most one set lookup.
  With no block the table does not exist. Traffic bridged inside br-lan or
  br-guest never reaches the forward hook, and destinations are public only.
- **MAC for LAN devices.** The MAC is the device's stored identity; its
  address changes with DHCP and a stale address could block another device.
  A rotated private Wi-Fi MAC is a new, unassigned device (not blocked,
  shown in the unassigned list) until it is recognised or claimed. WireGuard peers have fixed tunnel addresses
  and no MAC.
- **Fail open.** Every element has a lifetime of at most three poll
  intervals (`3 × poll_interval`, at most 900 s) and never beyond the block
  end. The server refreshes it with every sync. If the server, SSH or the
  container dies, blocks lift by themselves within that lifetime; a block
  also ends on time without the server. A reboot clears the table. There is
  no router cron and no daemon. After the last element expired on its own
  the empty table stays until the next apply or reboot (one lookup in an
  empty set per upload packet).

### Server side

- `enforce.Build` (pure, table-tested with an injected clock) turns groups,
  quota states, assigned devices and blockable addresses into
  the elements and a per-(person, group) block: `blocking`,
  `no_addresses`, `no_devices` or `truncated` (the router's 4096 limit), and
  the next moment the plan changes by itself.
- `enforce.Runner` syncs after every successful poll (the collector kicks
  it), on every change (quota reached, minutes earned, device assigned,
  unassigned or ignored, group edited), when a block ends (a timer), and
  at least every poll interval. It applies while any element is planned
  (which refreshes the lifetimes) and once more to clear what an earlier
  apply left (also across restarts: the stored status keeps the element
  counts). With every group in shadow and nothing applied before, it never
  calls the router.
- Applies use a second SSH connection, so a slow or failing apply never
  delays or drops snapshot collection. An agent without `apply` (exit 2,
  "usage") is reported as `unavailable` and collection goes on.
- **Real blocks are only router-confirmed ones.** A block shows "Blocked
  until …" only when the latest successful apply contained it and its
  elements can still be live (confirmed within the element lifetime);
  otherwise it is pending, failed (with the error) or unavailable. A
  confirmed count different from the plan's is a failure. Confirmed blocks
  are stored in `enforced_blocks` (first and last confirmation), apart from
  `would_be_blocks`; History shows both. A confirmed block that a later
  successful apply no longer contains ends then, and blocking again the same
  day is a new one.
- **Admins.** The limited person may use the dashboard too, so changes
  (people, devices, groups and their mode) can be limited to
  `proxy.admin_users`; others can only look. Empty keeps the phase 1
  behaviour (everyone may change everything) and logs a warning.
- **How a block ends.** At the quota's own end (the next reset for daily
  quotas, the end of the block for rolling ones); with earned minutes
  (below) until they are used, the only way to lift a block from the Today
  page;
  when the group is switched to shadow; or when the server has been down for
  three poll intervals and the elements expire on the router. Changes to a
  group's quota or a person's devices are evaluated again at once, so they
  can lift a block too. There is no "unblock for today": phase 3 had one,
  and the owner removed it because it made skipping a block too easy
  (migration 0009 drops its `unblocks` table).
- Timing: a block is applied about a second after the poll whose recompute
  reaches the limit (usage itself reaches the server with AdGuard's batched
  query log, so a block can start a few minutes after the limit). A group
  switched to shadow is applied about a second after the request.

### Earning minutes (practice games)

- On a blocked card ("Earn 5 minutes", with the group's reward) and on the
  Practice page. There are four games: multiplication, flags (which
  country's flag is this?), capitals, and mixed, which asks two questions of
  each in every stage. The page opens with the last game played,
  or the one its address names (`/practice?group=1&game=flags`). A round in
  progress can be continued there; the page says when another game would end
  it.
- A round is one whole game: three stages of six questions, each harder. All
  numbers are in `internal/game/rules.go`. The dashboard calls the whole a
  game and its stages rounds.

  | | Stage 1 | Stage 2 | Stage 3 |
  | --- | --- | --- | --- |
  | Multiplication | 3 to 9 × 3 to 9, 8 s | 3 to 9 × 10 to 12, 10 s | 3 to 6 × 13 to 19, 12 s |
  | Flags: countries of tier 1, 2, 3 | 4, 2, 0, 7 s | 3, 2, 1, 7 s | 2, 2, 2, 7 s |
  | Capitals: countries of tier 1, 2, 3 | 4, 2, 0, 8 s | 3, 2, 1, 8 s | 2, 2, 2, 8 s |

  No product has two factors above 9. Little-known countries (tier 3) are
  spread over the last two stages, among familiar ones, so that they can be
  learned. In a mixed game the flags and capitals of a stage (two each) are
  taken from one such mix of six, so a stage never has more tier 3 countries
  than the table says, and the first has none.
- Points: a right first answer gives 50, and up to 50 more for speed. In
  multiplication these stay full for 5 seconds, then fall evenly to 0 at the
  time limit; for flags and capitals they fall from the start. A wrong
  answer or a clock that runs out gives nothing: the right answer is shown,
  and the question comes back after two others (fewer at the end of its
  stage) until it is answered right, without a clock and without points.
  The round is over when every question was answered correctly.
- Stars: 40, 50, 60, 70 and 85% of the 1800 points give 1 to 5 stars. Each is
  a fifth of the group's reward. Without a star nothing is earned and the
  round does not count towards the day's rewarded rounds.
- The server measures the time. The dashboard reports when a question is on
  screen (`…/questions/{seq}/start`), so reading the last result or a slow
  image costs nothing; only the first report counts, and without one the
  clock runs from when the question was sent. An answer counts up to one
  second after the limit, for the network.
- Products are typed or tapped on a large keypad (the input uses
  `inputMode="none"`, so phones show the keypad only; a keyboard works
  directly).
- The play screen (`web/src/features/practice`) is a run out of a tunnel:
  each question is a wall, and its distance is the clock. It creeps while
  the speed points are full, then charges. A right answer breaks it, and the
  points fly into the bar with the stars; a miss leaves it standing with the
  right answer on it. The combo changes the colours and the power of the
  hits, each stage the material of the walls and the shape of the tunnel.
  - `game/` holds the rules of the screen as pure functions: combo and
    callouts, stars and worth, the phases of a game (ready, play, break,
    done). They only show what the server decides.
  - `effects/` holds the scene (one canvas), the sound (Web Audio, off until
    switched on) and the `Director`, the only place that ties events to
    effects. The loop sleeps when nothing moves, when the page is hidden and
    with reduced motion, which shows a still scene and no shakes or flights.
  - A question is a pair of parts, `Face` (what is on the wall) and `Answer`
    (the control), chosen by its `kind` in `components/questions.ts`. A
    choice shows a flag or a country and four options, for a tap or the keys
    1 to 4.
  - The clock of a question starts when its wall has landed. After a miss
    the right answer stays for two seconds (2.8 for a choice) or until the
    next key or tap, and the next clock waits for that.
  - A flag is loaded before its wall appears, during the break or the miss
    before it if there is one. Until then there are no options and no clock.
  - One tap answers a choice, so for 350 ms a new question takes no input
    when it, or the one before, is a choice: the second tap of a double tap
    is not an answer.
  - In a mixed game each wall has the sign of its game, and a sound tells
    that the game changes. Nothing else bright moves through the tunnel then:
    on top of the flying pieces it would flash more than three times a second.
- Flags and capitals offer four options, in a new order each time. The
  wrong ones come from the same region (from others only if it is too
  small). In the last stage of the flags game, a flag the person already knows
  (good or mastered) gets them from the six flags that look most like it
  instead. The wrong ones never could be right as well: flags that look the same (Chad
  and Romania, Indonesia and Monaco, Luxembourg and the Netherlands) are not
  offered together, and the other seat of a country with two is in no list.
- Countries (`internal/countries`) are the 193 UN members and the two
  observer states, with a familiarity tier from 1 to 3. The capital is the
  constitutional or official one; Israel, Palestine and Nauru have no agreed
  one and are not asked for it. The flags are SVG files from flag-icons in
  the binary; a test refuses scripts, event handlers and external references.
- It should teach: per person, game and fact (a country, or the unordered
  pair, so 3×7 and 7×3 share a record) the server keeps attempts, wrong answers, the correct
  streak and the answer time (each answer capped at 60 s). Questions are
  drawn by weight without replacement: unseen facts 3 (an unseen tier 3
  country only 1, so that those already met come back more often than new ones
  appear), otherwise
  `1 + 6 × wrong rate + min(4 × average / time limit, 3)`, +2 when the last
  answer was wrong, halved once mastered (three right in a row, in half the
  time limit or less on average). The limit is that of the game, or for a
  product that of its stage. Records of products that are no longer asked stay
  in the database and are not shown. A mixed round
  reads and writes the records of each question's own game and has none
  itself.
  The page shows the products of each stage in a grid and the countries by
  region (new, learning, good, mastered), between games only, because it
  holds the answers. For mixed, and while a round waits to be continued, it
  shows only the numbers of each game.
  The play screen shows how many missed questions still wait to be answered.
- The server generates the questions and checks every answer; the browser
  sees only the current question (prompt, options, the address of its image)
  and a sequence number. The image address holds the round and the sequence
  number, answers for the current question only, and the SVG's IDs are
  stripped of the country code, so nothing names the answer. An answer must name
  the current question (`seq`), and the store updates the round only if it
  is still active at that `seq`, so a replay, a second tab or a client
  "win" changes nothing (409). One active round per person (a unique index;
  starting the same game again resumes it, starting another abandons it), so
  rounds cannot run in parallel for a double reward. Rounds expire 20 minutes after the start. The round ID is a
  random 128-bit token. A practice round, or one for another group, gives
  way to a round that can earn minutes: starting one ends the old round
  (abandoned) and the page does not offer to resume it. A rewarded round for
  the same group is always resumed, never replaced.
- Reward: a finished round that started while the group was enforced and its
  limit used (and below the group's rewarded rounds per quota day) adds the
  stars' part of the group's reward minutes (default 5) to the person's
  allowance: a `grants` row with the whole minutes, rounded up because only
  whole minutes are charged. Eligibility is checked again at the win, and the
  daily cap inside the answer's transaction. More can be won while earned
  minutes are left.
- **Allowance.** `quota.Evaluate` is the only place that knows the rule, for
  blocking, the recorded blocks and the dashboard: allowance = limit + minutes
  earned in the quota period, and the group is blocked once the charged
  minutes reach it. Wins add up, in any order. A grant has no start and no
  end: nothing is used up while nobody uses the group.
  - *Daily:* the period runs from reset to reset, and a win counts for the
    one it was won in, also in the last minute. Nothing is carried over.
  - *Rolling:* a win ends the running block, the window goes on as it was
    before the block, and the limit is higher by the win's minutes for
    `window_min` after it.
  - *Minutes charged during a block* (the block reaches the router late, or
    an address is not blockable) are forgiven by the win that ends the block:
    the used minutes go back to the allowance they had reached. Otherwise they
    would eat the earned minutes, and a small win could fail to lift the
    block. They stay in the minutes charged today.
- A win ends the recorded would-be block at its minute, and a second block can
  start later the same day. So a recompute rewrites the blocks of the whole
  current quota period (for a rolling quota, of one block length), not only
  those of the last hour; the win itself triggers one. Blocks of earlier days
  change only with a replay, which applies today's rule.
- Migration 0011 turned the former breaks (`start`, `until`) into minutes.
  The old times stay in `old_start` and `old_until`; nothing reads them.
- Per-group settings: `reward minutes` (1 to 30, default 5) and `rewarded
  rounds per day` (0 = no limit, default 5; counted per quota day, or per
  local day for rolling quotas). Practice without a block or past the cap
  is allowed and the page says before the start that it earns nothing.
- Timing: the block is lifted about a second after the winning answer (a
  kick, then one apply that removes the person's elements). It returns after
  the poll that charges the last earned minute, like any other block.
- Games sit behind `game.Game` (facts, weighted question choice); the round
  rules (`game.Round`) are shared. A question carries its own game, kind
  (`number` or `choice`), answer text, options, stage and clock. A stored
  round is marked with the version of the rules; one from other rules is
  abandoned when it is next used.
- Anyone signed in to the dashboard may play (not only admins).

### Known bypasses

- A device that changes its MAC (private Wi-Fi address rotation) is a new
  device until it is recognised (see "Recognising a device with a new
  address") or claimed. Renaming the device as well, or blocking mDNS on it,
  defeats the recognition.
- Addresses the shared table has not seen often enough, or that also answer
  other names (shared CDN addresses, Google front ends), are never blocked:
  the service stays reachable through them. The Collector page shows
  collisions per group.
- IPv6 is not handled (the LAN has none).
- Mobile data without the VPN, and a VPN that tunnels all traffic, never
  reach the router's forward path for these destinations.
- Blocking an address also blocks anything else the device reaches there
  (by design only addresses exclusive to the group are used).
- A script can answer the questions instantly, and a changed dashboard can
  report a question as shown later than it was. The daily cap bounds both.
- Tapping at random reaches one star (8 right of 18) in about 6% of the flag
  and capital rounds at one tap a second or faster, and in 2% at one tap every
  two seconds. The daily cap bounds it.

## Devices and people

- Devices are identified by MAC; the IP is resolved from leases/ARP each
  poll. WireGuard peers are identified by their fixed tunnel IP.
- "This is my device": opening the dashboard from a device shows its MAC
  (from the client IP Traefik forwards) and lets the person claim it.
- The dashboard lists unassigned devices with catalogue traffic, which
  catches a new or rotated private Wi-Fi address.
- **Only devices assigned to a person have usage stored** (owner decision,
  2026-12-21: v1 covers only the owner's own devices). Per-minute usage
  (`usage_minutes`) exists only for assigned devices, and only from the
  moment they were assigned: claiming a device starts storing its usage
  then, with no history. An unassigned device keeps its identity (MAC or
  tunnel address, DHCP hostname, last address), the name and model it
  announces, when it was last seen and, per group, the last time it used the
  group (`device_groups`) — enough for the unassigned list, the claim flow
  and recognising it, no minutes and no bytes.
  Unassigning a device deletes its per-minute usage and keeps only that
  summary.
- A device can be **ignored** from the Devices page (only while
  unassigned): everything but its identity, the flag and whether a person
  ruled out recognising it is deleted, and nothing more is recorded about it.
  It is not asked for its name. It leaves the unassigned list and is
  shown in a separate "Ignored" list where it can be un-ignored. Claiming
  an ignored device ends ignoring it.
- Known gaps (documented, not solved): mobile data without the VPN; the
  guest Wi-Fi gives a phone a different private MAC (it can be claimed as
  another device); a browser configured with its own DoH provider bypasses
  AdGuard (its traffic counts only through the shared address table, when
  another device resolved the same exclusive addresses).

### Recognising a device with a new address

An assigned laptop came back with a new private (randomised) MAC and was a
new, unassigned device for hours: no usage, no block, and nobody noticed. It
sends no DHCP hostname, and its DNS goes through a work VPN. What it does do
is answer a **unicast** mDNS question for its own address: a PTR query for
`<reversed ip>.in-addr.arpa` with the QU bit to UDP port 5353 returns
`<name>.local` and, on a Mac, a `_device-info` record with the model. An
unprivileged socket in the container is enough. Nothing is multicast and
the router is not involved.

**Asking** (`internal/mdns`, `internal/recognise`). After each poll a
separate goroutine asks the devices that are due, at most 4 at once, one
second and one retry each. The poll, the accounting and enforcement never
wait for it; kicks during a round become one. Asked are only LAN devices in
`networks.clients` that sent something in the last 10 minutes and that the
router still maps to the address:

- assigned ones when first seen (also after a restart), when their address
  changed (at most every 10 minutes for that reason), then every 4 hours;
- unassigned ones that used a group in the last 10 minutes: at once, after
  silence again in 2, 4, 8 … minutes up to 4 hours, after an answer every
  4 hours.

Ignored devices and WireGuard peers are never asked, and the network is never
swept. Silence is normal (asleep, Android) and not logged as a problem.
Replies are untrusted: only from the asked address and port, for our question,
at most 4 KiB and 64 records per section, one single-label `.local` name of at
most 63 bytes of printable UTF-8. The parser is fuzz-tested. The last name and
model are stored with the device (`learned_name`, `learned_model`, migration
0010) and the name is shown when there is no label or hostname.

**Rules** (`recognise.Decide`, pure). A wrong match blocks somebody else's
device, so an unassigned device is assigned only if all of this holds:

1. Its MAC is locally administered, it is not ignored, and no person ever
   unassigned it.
2. Its name is distinctive: something is left after removing product, system
   and filler words, digits and single letters. `MacBook-Pro-2`, `iPhone-16e`
   and `localhost` never match. A person's name that is also a product word
   ("Max") does not count either.
3. The name equals (ignoring case) that of at least one assigned device, and
   all assigned devices with it belong to one person.
4. No such device is a different known model.
5. None of them is on the network now, and the device itself is.
6. No other unassigned device with the name is on the network, and none with
   the name was marked "not this device": then two devices are known to share
   the name, and a third address could be either.

**Who is on the network** (`internal/presence`). Leases and ARP entries stay
for hours. Download counters are no proof either: servers keep sending to a
connection whose client is gone. Only the device itself makes the *upload*
counter of one of its conntrack entries grow, or creates a new entry, so that
is the evidence, taken from every poll's snapshot and including connections to
the router (DNS). An answered mDNS question counts too. A device is present
for 10 minutes after its latest evidence. It is absent only if it gave none
while polls covered the whole 10 minutes; after a start or a gap of more
than three poll intervals nothing is assigned until they have. An awake
device sends something far more often than that. A sleeping one does not, so
a namesake of a sleeping device can be mistaken for it; that takes another
device with the same distinctive name, no conflicting model and a private
address. The price is that a device is recognised about 10 minutes after its
old address went silent, not at once. The evidence is kept in memory only.

**Effect.** The decision is made again inside the write transaction on the
rows as they are then, so it cannot race with an edit. The device gets the
owner, usage from that moment (no history), the label and hostname of the
match unless it has its own, and `recognised_from` / `recognised_at`. The
match is the same known model if there is one, then the device seen last. It
goes through the devices service like a manual assignment, which kicks
enforcement. Both addresses belong to the person, so they share the quota and
a minute used on both is charged once. The log has one INFO line with device
IDs, no names.

**A person has the last word** (`auto_assign`). "Not this device" on the
Devices page unassigns the device, removes the label and hostname it took over
and marks it `rejected`. A plain unassign marks it `never`. Neither is ever
assigned automatically again, also after ignoring it for a while; assigning it
by hand works as before (and turns `rejected` into `never`, so the name can
match again). Claiming a recognised device or giving it another owner
replaces the recognition. Migration 0010 marks unassigned devices that were
claimed or labelled before as `never`: somebody left them unassigned on
purpose, as far as one can tell.

Known limits: a device must have answered at least once before its address
changed. Names are what devices say, so a device renamed to match is taken
for the other one. As with any unassign, minutes a wrong match charged more
than an hour ago stay until a replay. Ignoring a rejected device erases its
name, so it no longer keeps that name from matching.

## Server

- Go service, SQLite, layered: transport (HTTP handlers, DTOs) → services
  (collector, attribution, activity, accounting, policy, enforcement
  planner) → repositories. The router link is an interface with a fake for
  tests; all detection logic is pure and table-tested with recorded
  fixtures.
- Web dashboard: React + TypeScript + shadcn/ui, feature folders, typed API
  module, React Query hooks.
- Auth: the dashboard sits behind the reverse proxy's forward-auth; the
  service trusts the identity and client-IP headers only from the
  configured proxy addresses.
- Raw per-minute data is kept 30 days, charged minutes 1 year.
- Health endpoint for monitoring (`/healthz`, `/readyz` incl. last
  successful poll age).
- Ships as a container image built only by GitHub Actions.

## Phases

1. Shadow mode: router `snapshot`, collector, attribution, activity,
   accounting, quotas evaluated but not enforced, dashboard, device claim.
2. Calibration week with Screen Time comparison; tune catalogue/thresholds.
3. Enforcement: router `apply` (nft only), per-group shadow or enforce,
   earned minutes; warnings later.

## Decisions made during phase 1

Choices the design left open, taken while building shadow mode.

- **Snapshot frame.** Text sections end at the next `@@` marker line; query
  log parts are length-framed (`@@querylog <rotated|current> <inode> <size>
  <offset> <length>` followed by exactly `<length>` bytes and a newline), so
  partial lines and marker-like text cannot break the frame. The agent copies
  each part through a temporary file in `/tmp` to know its exact length, and
  reads inode and size from the open descriptor (`/proc/self/fd/3`) so they
  match the bytes it sends.
- **Query log cursor.** Inode `0` means "no cursor": the agent sends the
  newest 8 MiB and the server drops the first partial line. The server only
  advances the cursor past complete lines; a trailing partial line is re-read
  next time. A capped rotated part keeps the cursor in the old file. After a
  restart the collector re-reads the last 1 MiB to rebuild the in-memory
  attribution table (lookup flags are idempotent, so this does not double
  count).
- **The agent's query log read must seek.** BusyBox `tail -c +N` reads the
  file from the start: on the router with a 436 MB `querylog.json` one
  snapshot took 2.9 s wall and 1.1 s system CPU, every poll. The agent reads
  with `dd bs=65536 skip=<offset/65536> | tail -c +<offset%65536+1> | head -c
  <limit>`, which seeks (0.00 s on the same router) and returns the same
  bytes; the router tests compare both at offset 0, inside a block, on block
  boundaries and at EOF, under dash and BusyBox ash.
- **Agent paths** are fixed in the script; `FOCUS_*` environment overrides
  exist for the tests only (SSH servers must not accept client environment).
- **Collision rule.** Any non-strong sighting of an address for the same
  client within its hold window — a name outside the catalogue, a shared
  front-end name or an exempt-marker name — or strong sightings for two
  groups make the address ambiguous. A cohosted sighting next to a strong
  one makes it ambiguous too; a cohosted sighting alone excludes the flow
  (see "Co-hosted domains"). Ambiguous bytes are stored per minute
  but never count.
- **Attribution sticks to the flow.** A flow takes the first lookup result
  that is not unknown and keeps it (group, strong or ambiguous) until it
  leaves conntrack, so an hour-long video or a kept-open app connection
  counts after its DNS entry's hold expires. A later lookup can only turn a
  strong flow ambiguous (a collision or a second group), never back. A flow
  first seen while unknown is classified once a new answer attributes it and
  counts from then on. The classification is stored with the flow tracker's
  per-flow state, so it is bounded by the conntrack table and dropped when
  the flow disappears or its tuple is reused (counter going backwards).
- **Bytes over time.** A flow's delta is spread over the minutes between the
  two polls in proportion to their overlap, so a 120 s poll fills both
  minutes. Polls more than three intervals apart start a new baseline
  instead of charging the whole gap. A flow first seen after a baseline is
  charged in full.
- **Exempt mode** applies only to minutes that reach the active threshold
  and stay inside the audio band (see "Active minutes"). Shared and
  exempt-marker lookups are stored as per-minute flags; with
  `audio_max_bytes_per_min` at 0 (Reddit) nothing is ever exempt.
- **Recompute.** Every poll re-derives the last 60 minutes (device
  outcomes, charged minutes) and the would-be blocks of the current quota
  period. Replay uses the same code for
  any range of up to 31 days, with current group settings and device owners.
- **Quota history.** Daily quotas replay from the start of the quota day;
  rolling quotas replay from max(24 h, window + block) before the range, so
  earlier blocks and their window restarts are included. Minutes inside a
  rolling would-be block are ignored, as an enforced block would have
  prevented them. Days on the dashboard and in History are local calendar
  days (midnight to midnight, like Screen Time), while the daily quota day
  starts at `reset_at`.
- **Device identity.** LAN devices by MAC (kind `wifi`, which also covers
  wired clients), WireGuard peers by tunnel address. Devices are created when
  they first show catalogue activity, or when claimed.
- **Seeded groups.** Reddit (daily 30 min) and YouTube (daily 60 min) with
  the design's domains; `m.youtube.com` is covered by the `youtube.com`
  suffix. Suffixes are unique across groups. Limits are placeholders for
  calibration.
- **Readiness** uses the stored last-success time, so it survives restarts.
- **Late DNS answers are backfilled.** AdGuard Home buffers query-log
  entries in memory (`querylog.size_memory`) and writes them in batches, so
  an answer reaches `querylog.json` 90 s to several minutes after the
  lookup (longer on a quiet network). A short connection was seen at a poll
  while its address was still unknown and had no new bytes by the time the
  answer arrived, so it was never counted (a live test: 3 minutes of
  requests to Reddit, 0 bytes), and a real session lost its first minutes.
  Now the collector keeps, per flow that is still unknown, its reply-byte
  deltas per minute for `attribution.backfill_window` (default 15 min), for
  live flows and for flows that already left conntrack. When a later answer
  attributes the flow, the kept bytes are charged to their original minutes
  (strong → bytes, ambiguous → ambiguous bytes and addresses) in addition to
  the current delta, and a live flow keeps the classification as usual. The
  lookup for a pending flow uses the time the flow was first seen, not now,
  so the answer's TTL/`min_hold` is judged from when the flow ran. Pending
  flows are capped (`attribution.backfill_max_flows`, default 20 000; drops
  are counted) and live in memory only: a restart loses them, which is safe
  (nothing is charged twice). The window is at most 20 min: backfilled
  minutes (window plus one flow spread of up to 6 min) and the gap bridging
  they can cause (up to 30 min) must stay inside the 60 minutes recomputed
  after every poll. Pending flows, backfilled bytes and drops are shown on
  the Collector page.
- **Flows that never leave the network are ignored** before the flow
  tracker: destinations inside the client networks (DNS to the router,
  LAN-to-LAN) or in `networks.local`. They are most new conntrack entries
  per poll and can never be catalogue traffic; they no longer count as
  flows or new flows.
- **Shared address table** (added after phase 1 shipped, approved by the
  owner on 2026-12-21; see "Shared address table"):
  - *Sightings are distinct seconds.* Times are kept to the second, and a
    strong sighting adds to the count only when it is newer than the
    group's last sighting. Re-reading query-log lines (the 1 MiB rewind
    after a restart, a failed poll) therefore never inflates the count; an
    out-of-order older line only moves first seen back.
  - *Only exclusive results classify a flow.* A shared ambiguous result
    leaves an Unknown flow Unknown: the device did not resolve the address,
    so its bytes are neither counted nor recorded as the device's own
    collision (per-device ambiguous numbers keep their meaning), and they
    can still be backfilled by a late answer of the device's own. A shared
    ambiguous result can only turn a flow that was shared-strong ambiguous
    (the collision rule).
  - *Client beats shared.* In `attribution.Stick`, a client result replaces
    a shared classification and is never replaced by one; within one
    source the existing rules hold (first known result sticks, strong can
    only turn ambiguous).
  - *Exempt-marker names count as "other"*, like the per-device collision
    rule: they are not strong, and `music.youtube.com` shares Google's front
    ends.
  - *Catalogue edits.* When a group loses a strong suffix between two polls,
    the table forgets that group's sightings (they may have been learned
    from names that no longer belong to it) and relearns them. Adding
    suffixes keeps them (revised with collision causes: forgetting on every
    change undid the heal). Threshold and quota edits keep the table. A
    removal followed by a restart before the next poll is not noticed; the
    outside/shared sightings of the moved name then make the address
    ambiguous at its next lookup anyway.
  - *Learned even with the fallback off.* `shared_fallback: false` only
    stops flows from using the table (attribution is exactly as before); the
    table is still learned and shown on the Collector page, so it can be
    judged before turning the fallback on, and phase 3 can use it.
  - *Visibility.* History shows per day and group the share of bytes from
    the shared list and the active device-minutes that had shared bytes.
    The Collector page shows the table size, exclusive and ambiguous
    addresses per group (an address below the minimum sightings counts as
    ambiguous), drops, and bytes attributed through the list since start;
    per-group counts are written by every poll.
  - *Write volume.* Only addresses changed in a poll are written (a few
    hundred at home); pruning and the summary walk the in-memory table once
    per poll each.
- **Collision causes** (added after a live miss on 2026-12-21: 6 minutes of
  Reddit counted 0 because `webview.devvit.net`, Reddit's developer
  platform, answers Reddit's own Fastly addresses and was not in the
  catalogue; one unknown sibling domain silently disabled the group, per
  device and for 14 days in the shared table, and nothing showed why).
  - *Cause.* For every other and shared sighting the cause is the
    registrable domain (eTLD+1, public suffix list including private
    entries) of the question name: `webview.devvit.net` → `devvit.net`.
    Per address (per client and address in the in-memory tracker) the last
    `attribution.MaxCauses` = 4 distinct causes are kept with their last
    sighting (expiry in the tracker). An older cause is evicted into a plain
    "sighting without cause" time, so the collision still holds but can no
    longer be explained or healed.
  - *Stored only in a group's footprint.* `shared_address_causes`
    (migration 0004) holds causes only for addresses with a group sighting;
    for any other address the row keeps only the folded times, as before
    (in memory the table keeps causes for every address, so the order of
    lookups does not matter until a restart). `other_seen` / `shared_seen`
    now mean the sightings without a cause row. Rows stored before 0004
    have no causes and keep their times: they are not healed and expire
    after the retention.
  - *Heal.* When the catalogue changes (any rule's group, suffix or class),
    and on the first poll after a start, both tables heal: a cause that the
    catalogue now covers as a strong name of group G (every name under it
    gets G strong; not when a more specific suffix below it has another
    group or class, such as `youtube.com` with `music.youtube.com`) is
    replaced by a G sighting at the cause's time, as if it had been looked
    up after the change. A cause healed into another group than the
    address's makes it ambiguous between the two, as a fresh lookup would.
    The heal runs in the collector at the next poll (it owns both tables),
    not in the group edit request, so it is at most one poll interval late.
  - *Live flows.* After a heal, flows whose sticky classification is
    ambiguous are judged again at the poll time and take the fresh result
    unless it is Unknown, so a long QUIC connection counts from the next
    poll; a flow whose DNS entry has expired stays ambiguous. This is the
    one exception to "a flow never moves from ambiguous back to strong".
  - *Visibility.* Every poll writes the top 10 causes per group
    (`shared_collisions`): domain, kind (outside the catalogue or a shared
    name), how many of the group's recent addresses it answered, last seen;
    sightings without a cause are one "not recorded" row. The Collector
    page shows them with the hint to add the domain to the group if it is
    the same service. History shows ambiguous data next to ambiguous
    minutes.
  - *Seed.* Reddit gained `devvit.net`, `redditblog.com`, `reddithelp.com`
    and `redditgifts.com`: Reddit names that resolved (checked 2026-12-21)
    straight to Reddit's four Fastly addresses without a CNAME to
    `reddit.map.fastly.net`. Reddit names that CNAME there
    (`i.reddituploads.com`, `www.redditblog.com`) are already covered;
    `redditmail.com` (AWS), `redditinc.com` (HubSpot) and `redditstatus.com`
    live elsewhere and do not collide. No YouTube name was added then (but
    see "Co-hosted domains": `gvt1.com` shares YouTube's cache servers).
    Migration 0005 adds the Reddit names to an existing group named
    "Reddit" when no group lists them yet.
- **Co-hosted domains** (added after a live miss on 2026-12-22: a device
  whose DNS goes through its own VPN streamed YouTube over QUIC from one
  ISP-hosted Google cache address and nothing was stored, not even
  ambiguous bytes; the evening before, another client had looked up many
  `rrN---sn-*.gvt1.com` names, Google's download CDN, which resolve to the
  same cache servers as `rrN---sn-*.googlevideo.com`).
  - *Two problems.* Outside the catalogue, every `gvt1.com` answer was a
    collision, so YouTube cache addresses with a sighting became ambiguous
    in the shared table for 14 days. And an address only ever answered for
    `gvt1.com` had no YouTube sighting at all, so it was unknown to the
    group. Ignoring `gvt1.com` would fix only the first.
  - *Class `cohosted`.* An answer for a co-hosted name of group G is a G
    sighting in the shared table, like a strong one (the table does not
    tell them apart), and never a collision there. In the per-device
    tracker it is kept apart: an address the device resolved only for a
    co-hosted name is **excluded** (status `Excluded`): its bytes are not
    counted, not stored as ambiguous, and the shared table may not claim the
    flow. A Chrome or Play download is not watching YouTube. A device that
    resolved the address both for a co-hosted and a strong name gets the
    usual collision (ambiguous). An excluded flow stays excluded; a later
    strong answer of the device's own turns it ambiguous. Names outside the
    catalogue and shared-class names on the same address still make it
    ambiguous in both tables. A cohosted name gives no presence signal.
  - *Accepted trade-off.* On a device whose DNS focus cannot see, a
    `gvt1.com` download from a cache address is indistinguishable from
    video and is charged to YouTube. A device that looks the name up
    through AdGuard is charged nothing for it, except that its first poll
    can be charged through the shared table when AdGuard's batched query
    log has not delivered its own answer yet (see "Late DNS answers"); from
    the poll that has the answer the flow is excluded.
  - *Minimum sightings kept at 2.* A cohosted name adds sightings, so the
    minimum is reached sooner than before (the live table had YouTube
    addresses with a single `googlevideo.com` sighting, which the healed
    `gvt1.com` cause brings to 2). An address learned from one lookup only
    (a client that looks up each `rrN---sn-*` name once) stays unused until
    a second lookup of any client in the retention. That is the purpose of
    the minimum: one answer cannot tell the service's footprint from a
    one-off. Sightings are distinct seconds and an older line only moves
    first seen back, so a re-read does not reach the minimum by itself. If
    the Collector page shows addresses stuck as ambiguous with no cause,
    `attribution.shared_min_sightings: 1` is the knob.
  - *Seed and migration.* YouTube's seed has `gvt1.com` as cohosted.
    Migration 0006 rebuilds `group_domains` to allow the class (SQLite
    cannot alter a CHECK constraint) and adds `gvt1.com` to an existing
    group named "YouTube" unless a group already lists it. Addresses whose
    collision has a stored `gvt1.com` cause are healed by the first poll
    after the start, like any other cause the catalogue now covers: the
    cause becomes a YouTube sighting, so they count again without waiting
    14 days. Healing a cause into a cohosted name works in both tables (in
    the tracker it becomes an exclusion). Sightings stored without a cause
    (`other_seen`) cannot be told apart from a genuine collision and are
    left alone: they keep the address ambiguous (or, without a group
    sighting, keep it unknown) until they age out after the retention.
  - *Removing* a cohosted suffix, like a strong one, makes the shared table
    forget the group's sightings.
  - *Phase 3.* Decided with enforcement: an address with enough strong
    sightings is blocked even if a co-hosted name also answered it (a
    download from that cache is blocked during a YouTube block); an address
    known only through a co-hosted name never is. The shared table counts
    strong sightings apart for this (migration 0007; rows stored before keep
    their sightings as strong only for groups without a co-hosted name).
- **Client address from the proxy.** The viewer's address is the trusted
  proxy's `X-Real-Ip`, then the right-most untrusted `X-Forwarded-For`
  entry. Found live: when the proxy trusts a CDN's forwarded headers, the
  right-most `X-Forwarded-For` entry is the CDN edge while `X-Real-Ip` is the
  client the proxy determined. An `X-Real-Ip` that is itself a trusted proxy
  falls back to `X-Forwarded-For`; an unparsable or repeated one makes the
  address unknown.
- **Viewers outside the home network.** When the viewer's address is not in
  `networks.clients`, the request reached focus from outside (the device does
  not use the home DNS, so the dashboard name resolved to the public
  address). `/api/me` reports `outside` without asking the router, "This
  device" says so and points to the device list, and a claim is refused.
- **Toolchain.** `go 1.26.5` (newest installed) with `toolchain go1.26.12`,
  because govulncheck reports standard-library vulnerabilities fixed after
  1.26.5. The dashboard uses TypeScript 6.0 because typescript-eslint does not
  support TypeScript 7 yet.


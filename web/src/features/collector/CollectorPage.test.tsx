import { screen, within } from "@testing-library/react";
import { mockApi, renderWithProviders } from "@/test/render";
import { CollectorPage } from "./CollectorPage";
import type { CollectorStatus } from "./api";

const status: CollectorStatus = {
  ready: true,
  poll_interval_sec: 60,
  last_poll_at: "2026-12-21T18:00:00Z",
  last_success_at: "2026-12-21T18:00:00Z",
  last_error: "",
  last_duration_ms: 120,
  router_now: "2026-12-21T18:00:00Z",
  flows: 10,
  new_flows: 2,
  querylog_lines: 50,
  querylog_bytes: 10_000,
  skipped_bytes: 0,
  parse_errors: 0,
  unresolved_ips: 0,
  attribution_size: 40,
  pending_flows: 0,
  backfilled_bytes: 0,
  pending_dropped: 0,
  shared: {
    fallback: true,
    size: 1234,
    dropped: 5,
    bytes: 2_500_000,
    groups: [
      { group_id: 1, name: "Reddit", exclusive: 40, ambiguous: 7 },
      { group_id: 2, name: "YouTube", exclusive: 300, ambiguous: 12 },
    ],
  },
  collisions: [
    {
      group_id: 1,
      name: "Reddit",
      causes: [
        { domain: "devvit.net", kind: "other", addresses: 4, last_seen: "2026-12-21T17:59:00Z" },
        { domain: "", kind: "other", addresses: 2, last_seen: "2026-12-20T10:00:00Z" },
      ],
    },
    { group_id: 2, name: "YouTube", causes: [] },
  ],
  enforcement: {
    state: "",
    last_attempt_at: null,
    last_success_at: null,
    last_error: "",
    lan_elements: 0,
    wg_elements: 0,
    active_blocks: 0,
    dropped_elements: 0,
    min_sightings: 3,
  },
};

const me = { user: "alex", client_ip: "10.0.0.2", timezone: "UTC", pending: false, outside: false, resolved: false, device: null };

describe("CollectorPage", () => {
  it("shows the shared address list per group", async () => {
    mockApi({ "GET /api/collector": status, "GET /api/me": me });
    renderWithProviders(<CollectorPage />);
    expect(await screen.findByText("Shared address list")).toBeInTheDocument();
    expect(screen.getByText("Fallback on")).toBeInTheDocument();
    expect(screen.getByText("1234")).toBeInTheDocument();
    expect(screen.getByText("40 exclusive · 7 ambiguous")).toBeInTheDocument();
    expect(screen.getByText("300 exclusive · 12 ambiguous")).toBeInTheDocument();
    expect(screen.getByText("2.5 MB")).toBeInTheDocument();
  });

  it("shows that blocking is unused until a group is enforced", async () => {
    mockApi({ "GET /api/collector": status, "GET /api/me": me });
    renderWithProviders(<CollectorPage />);
    expect(await screen.findByText("Blocking")).toBeInTheDocument();
    expect(screen.getByText("Not used")).toBeInTheDocument();
  });

  it("shows a failed apply with its error", async () => {
    mockApi({
      "GET /api/collector": {
        ...status,
        enforcement: { ...status.enforcement, state: "failed", last_error: "agent exited with status 4: nft failed", lan_elements: 4, active_blocks: 1 },
      },
      "GET /api/me": me,
    });
    renderWithProviders(<CollectorPage />);
    expect(await screen.findByText("Failed")).toBeInTheDocument();
    expect(screen.getByText(/nft failed/)).toBeInTheDocument();
    expect(screen.getByText("4 by MAC · 0 by tunnel address")).toBeInTheDocument();
  });

  it("shows what makes each group's addresses ambiguous", async () => {
    mockApi({ "GET /api/collector": status, "GET /api/me": me });
    renderWithProviders(<CollectorPage />);
    const reddit = await screen.findByRole("region", { name: "Reddit collisions" });
    expect(within(reddit).getByText("devvit.net")).toBeInTheDocument();
    // Out of the group's 47 recent addresses (40 exclusive + 7 ambiguous).
    expect(within(reddit).getByText("4 of 47")).toBeInTheDocument();
    expect(within(reddit).getByText("Not recorded")).toBeInTheDocument();
    expect(screen.getByText(/add it to the group/)).toBeInTheDocument();
    const youtube = screen.getByRole("region", { name: "YouTube collisions" });
    expect(within(youtube).getByText("No collisions.")).toBeInTheDocument();
  });
});

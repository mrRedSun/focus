import { screen } from "@testing-library/react";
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
};

describe("CollectorPage", () => {
  it("shows the shared address list per group", async () => {
    mockApi({ "GET /api/collector": status, "GET /api/me": { user: "alex", client_ip: "10.0.0.2", timezone: "UTC", pending: false, outside: false, resolved: false, device: null } });
    renderWithProviders(<CollectorPage />);
    expect(await screen.findByText("Shared address list")).toBeInTheDocument();
    expect(screen.getByText("Fallback on")).toBeInTheDocument();
    expect(screen.getByText("1234")).toBeInTheDocument();
    expect(screen.getByText("40 exclusive · 7 ambiguous")).toBeInTheDocument();
    expect(screen.getByText("300 exclusive · 12 ambiguous")).toBeInTheDocument();
    expect(screen.getByText("2.5 MB")).toBeInTheDocument();
  });
});

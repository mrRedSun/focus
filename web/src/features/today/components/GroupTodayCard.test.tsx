import { act, screen } from "@testing-library/react";
import { mockApi, renderWithProviders } from "@/test/render";
import type { Enforcement, GroupToday } from "../types";
import { GroupTodayCard } from "./GroupTodayCard";

const blocking: Enforcement = {
  status: "blocking",
  router: "applied",
  since: "2026-12-21T19:30:00Z",
  until: "2026-12-22T03:00:00Z",
  confirmed_at: "2026-12-21T19:31:00Z",
  addresses: ["203.0.113.10", "203.0.113.11"],
  applied_addresses: ["203.0.113.10", "203.0.113.11"],
  devices: 2,
  exception: null,
  last_error: "",
};

function group(e: Enforcement | null, mode: "shadow" | "enforce" = "enforce"): GroupToday {
  return {
    group_id: 1,
    name: "Reddit",
    mode,
    enforcement: e,
    charged_min: 35,
    charged: [],
    quota: {
      model: "daily",
      limit_min: 30,
      used_min: 35,
      remaining_min: 0,
      would_block: true,
      blocked_until: "2026-12-22T03:00:00Z",
      window_start: "2026-12-21T03:00:00Z",
      next_reset: "2026-12-22T03:00:00Z",
    },
    would_be_blocks: [],
    devices: [],
    reward: { minutes: 3, rounds: 5 },
    earned_min: 0,
  };
}

function renderCard(g: GroupToday) {
  return renderWithProviders(
    <GroupTodayCard
      group={g}
      dayStart="2026-12-21T00:00:00Z"
      dayEnd="2026-12-22T00:00:00Z"
      timeZone="UTC"
    />,
  );
}

describe("GroupTodayCard enforcement", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("says blocked only when the router confirmed it, with the addresses", () => {
    mockApi({});
    renderCard(group(blocking));
    expect(screen.getByText(/^Blocked until/)).toBeInTheDocument();
    expect(screen.getByText(/router confirmed 2 addresses on 2 devices/)).toBeInTheDocument();
    expect(screen.getByText("203.0.113.11")).toBeInTheDocument();
  });

  it.each([
    ["pending", /waiting for the router to confirm/],
    ["failed", /nft failed/],
    ["unavailable", /Install the current focus-agent/],
  ] as const)("never claims a %s block is in place", (router, text) => {
    mockApi({});
    renderCard(group({ ...blocking, router, applied_addresses: [], confirmed_at: null, last_error: "nft failed" }));
    expect(screen.queryByText(/^Blocked until/)).not.toBeInTheDocument();
    expect(screen.getByText(/Quota used · block until/)).toBeInTheDocument();
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it("explains a block without known addresses", () => {
    mockApi({});
    renderCard(group({ ...blocking, status: "no_addresses", addresses: [], applied_addresses: [] }));
    expect(screen.getByText(/no address of this group is known well enough/)).toBeInTheDocument();
  });

  it("offers to earn minutes while blocked, and no way to unblock", () => {
    mockApi({});
    renderCard(group(blocking));
    expect(screen.getByRole("link", { name: "Earn up to 3 minutes" })).toHaveAttribute("href", "/practice?group=1");
    expect(screen.queryByRole("button", { name: /unblock/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /unblock/i })).not.toBeInTheDocument();
  });

  it("counts down an earned break and shows the earned minutes", () => {
    vi.useFakeTimers({ now: new Date("2026-12-21T20:00:00Z"), toFake: ["Date", "setInterval", "clearInterval"] });
    try {
      mockApi({});
      renderCard({
        ...group({ ...blocking, status: "excepted", exception: { kind: "earned", start: "2026-12-21T19:59:00Z", until: "2026-12-21T20:02:41Z" } }),
        earned_min: 2,
      });
      expect(screen.getByRole("timer")).toHaveTextContent("2:41");
      expect(screen.getByText(/blocked again at/)).toBeInTheDocument();
      expect(screen.getByText(/2 min in earned breaks/)).toBeInTheDocument();
      // A break can be extended by another round.
      expect(screen.getByRole("link", { name: "Earn up to 3 minutes" })).toBeInTheDocument();
      act(() => {
        vi.advanceTimersByTime(161_000);
      });
      expect(screen.getByRole("timer")).toHaveTextContent("Break over");
    } finally {
      vi.useRealTimers();
    }
  });

  it("shadow groups still say would block, with nothing to earn", () => {
    mockApi({});
    renderCard(group(null, "shadow"));
    expect(screen.getByText(/Would block until/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Earn/ })).not.toBeInTheDocument();
  });
});

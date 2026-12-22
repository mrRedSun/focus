import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, renderWithProviders } from "@/test/render";
import type { Group } from "../types";
import { GroupEditor } from "./GroupEditor";

const reddit: Group = {
  id: 1,
  name: "Reddit",
  domains: [{ suffix: "reddit.com", class: "strong" }],
  detection: {
    active_bytes_per_min: 300000,
    audio_max_bytes_per_min: 0,
    exempt_marker_window_min: 10,
    foreground_window_min: 3,
    gap_bridge_min: 2,
  },
  quota: { model: "rolling", limit_min: 20, reset_at: "", window_min: 120, block_min: 30 },
  mode: "shadow",
  reward: { minutes: 3, rounds: 5 },
};

describe("GroupEditor", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("shows the rolling fields and saves changes", async () => {
    const calls = mockApi({ "PUT /api/groups/1": reddit });
    const onSaved = vi.fn();
    renderWithProviders(<GroupEditor group={reddit} onSaved={onSaved} />);
    expect(screen.getByLabelText("Window (minutes)")).toHaveValue(120);
    expect(screen.queryByLabelText("Day resets at")).not.toBeInTheDocument();

    const limit = screen.getByLabelText("Limit (minutes)");
    await userEvent.clear(limit);
    await userEvent.type(limit, "25");
    await userEvent.click(screen.getByRole("button", { name: "Add domain" }));
    await userEvent.type(screen.getByLabelText("Domain 2"), "redd.it");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalled();
    });
    const put = calls.find((c) => c.method === "PUT");
    expect(put?.body).toMatchObject({
      name: "Reddit",
      domains: [{ suffix: "reddit.com", class: "strong" }, { suffix: "redd.it", class: "strong" }],
      quota: { model: "rolling", limit_min: 25, reset_at: "", window_min: 120, block_min: 30 },
      mode: "shadow",
    });
  });

  it("explains each blocking mode and keeps an enforced group enforced", async () => {
    const enforced: Group = { ...reddit, mode: "enforce" };
    const calls = mockApi({ "PUT /api/groups/1": enforced });
    renderWithProviders(<GroupEditor group={enforced} onSaved={vi.fn()} />);
    expect(screen.getByText(/Shared CDN and front-end addresses are never blocked/)).toBeInTheDocument();
    const limit = screen.getByLabelText("Limit (minutes)");
    await userEvent.clear(limit);
    await userEvent.type(limit, "21");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => {
      expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ mode: "enforce" });
    });
  });

  it("checks the reward settings", async () => {
    const calls = mockApi({});
    renderWithProviders(<GroupEditor group={reddit} onSaved={vi.fn()} />);
    const minutes = screen.getByLabelText("Minutes per won round");
    await userEvent.clear(minutes);
    await userEvent.type(minutes, "45");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("At most 30")).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("starts new groups in shadow mode", () => {
    mockApi({});
    renderWithProviders(<GroupEditor group={null} onSaved={vi.fn()} />);
    expect(screen.getByText(/Nothing is blocked/)).toBeInTheDocument();
  });

  it("blocks invalid input before it reaches the server", async () => {
    const calls = mockApi({});
    renderWithProviders(<GroupEditor group={reddit} onSaved={vi.fn()} />);
    const limit = screen.getByLabelText("Limit (minutes)");
    await userEvent.clear(limit);
    await userEvent.type(limit, "500");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Must not exceed the window")).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("shows server field errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { code: "conflict", message: "domain reddit.com already belongs to another group: conflict" } }), {
          status: 409,
        }),
      ),
    );
    renderWithProviders(<GroupEditor group={null} onSaved={vi.fn()} />);
    await userEvent.type(screen.getByLabelText("Name"), "Copy");
    await userEvent.type(screen.getByLabelText("Domain 1"), "reddit.com");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText(/already belongs to another group/)).toBeInTheDocument();
  });
});

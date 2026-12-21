import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, renderWithProviders } from "@/test/render";
import { DevicesPage } from "./DevicesPage";
import type { DeviceListItem } from "./types";

function device(over: Partial<DeviceListItem>): DeviceListItem {
  return {
    id: 1, kind: "wifi", ident: "02:00:00:00:00:01", label: "", hostname: "", person_id: null, last_ip: "",
    first_seen: null, last_seen: null, claimed_by: "", ignored: false, assigned_at: null, recent: [], touched: [],
    ...over,
  };
}

const devices = [
  device({ id: 1, hostname: "tablet", touched: [{ group_id: 2, last_seen: "2026-12-21T18:20:00Z" }] }),
  device({ id: 2, ident: "02:00:00:00:00:02", ignored: true }),
  device({ id: 3, hostname: "phone", person_id: 1 }),
];

describe("DevicesPage", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("lists unassigned devices with only the groups they used, and ignores one", async () => {
    const calls = mockApi({
      "GET /api/devices": devices,
      "GET /api/people": [{ id: 1, name: "Alex" }],
      "GET /api/groups": [{ id: 2, name: "YouTube", domains: [], detection: {}, quota: {} }],
      "GET /api/me": { user: "alex", client_ip: "", timezone: "UTC", pending: false, outside: false, resolved: false, device: null },
      "PUT /api/devices/1/ignored": { ...devices[0], ignored: true },
    });
    renderWithProviders(<DevicesPage />);
    const unassigned = (await screen.findByText("Unassigned", { selector: "[data-slot=card-title]" })).closest("[data-slot=card]") as HTMLElement;
    expect(within(unassigned).getByText("tablet")).toBeInTheDocument();
    expect(within(unassigned).getByText(/YouTube Dec 21/)).toBeInTheDocument();
    // The ignored device is listed apart, not among the unassigned ones.
    expect(within(unassigned).queryByText("02:00:00:00:00:02")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Stop ignoring" })).toBeInTheDocument();

    await userEvent.click(within(unassigned).getByRole("button", { name: "Ignore" }));
    await waitFor(() => {
      expect(calls.find((c) => c.method === "PUT")).toEqual({
        method: "PUT", path: "/api/devices/1/ignored", body: { ignored: true },
      });
    });
  });
});

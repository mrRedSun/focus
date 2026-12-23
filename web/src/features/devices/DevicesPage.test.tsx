import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, renderWithProviders } from "@/test/render";
import { DevicesPage } from "./DevicesPage";
import type { DeviceListItem } from "./types";

function device(over: Partial<DeviceListItem>): DeviceListItem {
  return {
    id: 1, kind: "wifi", ident: "02:00:00:00:00:01", label: "", hostname: "", person_id: null, last_ip: "",
    first_seen: null, last_seen: null, claimed_by: "", ignored: false, assigned_at: null, learned_name: "", recognised: null, recent: [], touched: [],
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

  const recognised = [
    device({ id: 1, label: "Laptop", person_id: 1 }),
    device({
      id: 2, ident: "02:00:00:00:00:02", label: "Laptop", person_id: 1, learned_name: "Zephyr",
      recognised: { device_id: 1, at: "2026-12-21T18:20:00Z" },
    }),
  ];
  const others = {
    "GET /api/people": [{ id: 1, name: "Alex" }],
    "GET /api/groups": [],
    "GET /api/me": { user: "alex", client_ip: "", timezone: "UTC", pending: false, outside: false, resolved: false, device: null },
  };

  it("says that a device was recognised and lets the owner undo it", async () => {
    const calls = mockApi({
      ...others,
      "GET /api/devices": recognised,
      "DELETE /api/devices/2/recognition": { ...recognised[1], person_id: null, recognised: null },
    });
    renderWithProviders(<DevicesPage />);
    // Only the recognised device has the action, described by the note.
    const undo = await screen.findByRole("button", { name: "Not this device" });
    expect(undo).toHaveAccessibleDescription(/^Recognised as Laptop after its Wi-Fi address changed \(Dec 21/);
    expect(within(undo.closest("tr") as HTMLElement).getByText("02:00:00:00:00:02")).toBeInTheDocument();

    await userEvent.click(undo);
    await waitFor(() => {
      expect(calls.filter((c) => c.method === "DELETE")).toEqual([
        { method: "DELETE", path: "/api/devices/2/recognition", body: undefined },
      ]);
    });
    await waitFor(() => {
      expect(calls.filter((c) => c.path === "/api/devices")).toHaveLength(2);
    });
  });

  it("shows why undoing a recognition failed", async () => {
    mockApi({ ...others, "GET /api/devices": recognised });
    renderWithProviders(<DevicesPage />);
    await userEvent.click(await screen.findByRole("button", { name: "Not this device" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("DELETE /api/devices/2/recognition");
  });

  it("names a device by what it calls itself when nothing better is known", async () => {
    mockApi({
      ...others,
      "GET /api/devices": [
        device({ id: 1, learned_name: "Zephyr" }),
        device({ id: 2, ident: "02:00:00:00:00:02", hostname: "tablet", learned_name: "Quokka" }),
      ],
    });
    renderWithProviders(<DevicesPage />);
    expect(await screen.findByText("Zephyr")).toBeInTheDocument();
    expect(screen.getByText("tablet")).toBeInTheDocument();
    expect(screen.queryByText("Quokka")).not.toBeInTheDocument();
  });
});

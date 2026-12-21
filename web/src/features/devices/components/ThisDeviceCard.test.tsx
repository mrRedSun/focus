import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { mockApi, renderWithProviders } from "@/test/render";
import { ThisDeviceCard } from "./ThisDeviceCard";

const device = {
  id: 3, kind: "wifi", ident: "02:00:00:00:00:01", label: "", hostname: "phone", person_id: 1,
  last_ip: "10.20.0.20", first_seen: null, last_seen: null, claimed_by: "alex",
};

describe("ThisDeviceCard", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("explains when the address is unknown to the router", async () => {
    mockApi({
      "GET /api/me": { user: "alex", client_ip: "10.20.0.99", timezone: "UTC", pending: false, outside: false, resolved: false, device: null },
      "GET /api/people": [],
    });
    renderWithProviders(<ThisDeviceCard />);
    expect(await screen.findByText(/10.20.0.99 is not in the router's leases/)).toBeInTheDocument();
    expect(screen.queryByText(/outside the home network/)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "This is my device" })).not.toBeInTheDocument();
  });

  it("says plainly when the request came from outside the home network", async () => {
    mockApi({
      "GET /api/me": { user: "alex", client_ip: "198.51.100.7", timezone: "UTC", pending: false, outside: true, resolved: false, device: null },
      "GET /api/people": [],
    });
    renderWithProviders(<ThisDeviceCard />);
    expect(
      await screen.findByText(
        "You reached focus from outside the home network (198.51.100.7), so it can't tell which device this is. Use the home DNS on this device, or assign it from the device list below.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/not in the router's leases/)).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "This is my device" })).not.toBeInTheDocument();
  });

  it("says when the router has not been read yet", async () => {
    mockApi({
      "GET /api/me": { user: "alex", client_ip: "10.20.0.20", timezone: "UTC", pending: true, outside: false, resolved: false, device: null },
      "GET /api/people": [],
    });
    renderWithProviders(<ThisDeviceCard />);
    expect(await screen.findByText(/has not been read yet/)).toBeInTheDocument();
  });

  it("claims the device for the chosen person", async () => {
    const calls = mockApi({
      "GET /api/me": {
        user: "alex", client_ip: "10.20.0.20", timezone: "UTC", pending: false, outside: false, resolved: true, kind: "wifi",
        ident: "02:00:00:00:00:01", hostname: "phone", device: { ...device, person_id: 1 },
      },
      "GET /api/people": [{ id: 1, name: "Alex" }],
      "POST /api/devices/claim": device,
    });
    renderWithProviders(<ThisDeviceCard />);
    expect(await screen.findByText(/belongs to Alex/)).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Label"), "iPhone");
    await userEvent.click(screen.getByRole("button", { name: "This is my device" }));
    await waitFor(() => {
      expect(calls.find((c) => c.method === "POST")?.body).toEqual({ person_id: 1, label: "iPhone" });
    });
  });

  it("requires a person before claiming", async () => {
    const calls = mockApi({
      "GET /api/me": {
        user: "alex", client_ip: "10.20.0.20", timezone: "UTC", pending: false, outside: false, resolved: true, kind: "wifi",
        ident: "02:00:00:00:00:01", hostname: "phone", device: null,
      },
      "GET /api/people": [{ id: 1, name: "Alex" }],
    });
    renderWithProviders(<ThisDeviceCard />);
    await userEvent.click(await screen.findByRole("button", { name: "This is my device" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Choose a person");
    expect(calls.some((c) => c.method === "POST")).toBe(false);
  });
});

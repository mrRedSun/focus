import { screen, waitFor, within } from "@testing-library/react";
import { SelectedPersonContext } from "@/features/people/selected-person-context";
import { mockApi, renderWithProviders } from "@/test/render";
import { AboutPage } from "./AboutPage";
import { collector, devices, groups } from "./fixtures";
import { sections } from "./sections";

const people = [{ id: 1, name: "Alex" }, { id: 2, name: "Kim" }];

function renderPage(personId: number | null = 1) {
  return renderWithProviders(
    <SelectedPersonContext value={{ personId, setPersonId: vi.fn() }}>
      <AboutPage />
    </SelectedPersonContext>,
  );
}

function card(title: string): HTMLElement {
  return screen.getByText(title, { selector: "[data-slot=card-title]" }).closest("[data-slot=card]") as HTMLElement;
}

/** Everything that must be readable whatever the API says. */
function expectExplanation() {
  for (const s of sections) {
    expect(screen.getByRole("heading", { level: 2, name: s.title })).toHaveAttribute("id", s.id);
  }
  expect(screen.getAllByRole("img")).toHaveLength(6);
  expect(screen.getByText(/focus cannot see pages, posts, videos/)).toBeInTheDocument();
}

describe("AboutPage", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("shows the owner's own values", async () => {
    mockApi({ "GET /api/groups": groups, "GET /api/collector": collector, "GET /api/devices": devices, "GET /api/people": people });
    renderPage();
    expect(await screen.findByText("35 min a day, blocking")).toBeInTheDocument();
    expect(screen.getByText("1 h in any 3 h, measuring only")).toBeInTheDocument();
    expect(await screen.findByText(/42 addresses are only Reddit\. 7 more are ambiguous/)).toBeInTheDocument();
    expect(screen.getByText(/1 address is only YouTube\. 1 more is ambiguous/)).toBeInTheDocument();
    expect(screen.getByText(/every 40 seconds/)).toBeInTheDocument();
    expect(screen.getByText(/at least 6 lookups of a strong name/)).toBeInTheDocument();
    expect(screen.getByText(/now 2 minutes/)).toBeInTheDocument();
    expect(within(card("Your thresholds")).getByText(/Counts from 250 kB a minute.*Audio band off/)).toBeInTheDocument();
    expect(within(card("Your thresholds")).getByText(/up to 1.5 MB a minute, music marker valid 10 min/)).toBeInTheDocument();
    expect(within(card("Blocking in your groups")).getByText(/After 35 min a day, blocked until the reset at 05:00/)).toBeInTheDocument();
    expect(within(card("Blocking in your groups")).getByText(/would be blocked for 1 h 30 min/)).toBeInTheDocument();
    expect(within(card("What a won round earns")).getByText("4 min per won round, at most 1 rewarded round a day")).toBeInTheDocument();
    expect(within(card("Co-hosted (teaches addresses)")).getByText("gvt1.com", { exact: false, selector: "p" })).toBeInTheDocument();
    expectExplanation();
  });

  it("lists only the selected person's devices and counts the unassigned ones", async () => {
    mockApi({ "GET /api/devices": devices, "GET /api/people": people });
    renderPage();
    expect(await screen.findByText("Juniper laptop")).toBeInTheDocument();
    const mine = card("Devices of Alex");
    expect(within(mine).getByText(/recognised by its name/)).toBeInTheDocument();
    expect(within(mine).getByText(/WireGuard tunnel address/)).toBeInTheDocument();
    expect(within(mine).getByText(/1 device has no owner/)).toBeInTheDocument();
    expect(screen.queryByText("Somebody's tablet")).not.toBeInTheDocument();
  });

  it("explains everything while the values load", () => {
    vi.stubGlobal("fetch", vi.fn(() => new Promise(() => undefined)));
    renderPage(null);
    expectExplanation();
    expect(screen.getByText(/about once a minute/)).toBeInTheDocument();
    expect(screen.getByText(/several lookups of a strong name/)).toBeInTheDocument();
    expect(screen.getAllByLabelText("Loading your values").length).toBeGreaterThan(0);
  });

  it("explains everything when the API fails", async () => {
    mockApi({});
    renderPage(null);
    // Every live card says so, once its own request has failed.
    await waitFor(() => { expect(screen.getAllByText(/Could not load your values/)).toHaveLength(6); });
    expectExplanation();
    expect(screen.getByText(/about once a minute/)).toBeInTheDocument();
  });

  it("works with no groups, people or devices", async () => {
    mockApi({
      "GET /api/groups": [],
      "GET /api/collector": { ...collector, shared: { ...collector.shared, groups: [] } },
      "GET /api/devices": [],
      "GET /api/people": [],
    });
    renderPage(null);
    expect(await screen.findAllByText(/No groups yet\. Add one/)).toHaveLength(4);
    expect(await screen.findByText("No person is selected.")).toBeInTheDocument();
    expect(await screen.findByText(/nothing to learn addresses for/)).toBeInTheDocument();
    expectExplanation();
  });

  it("gives every example minute in words", () => {
    mockApi({});
    renderPage();
    const list = screen.getByRole("list", { name: "Example minutes" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(12);
    expect(within(list).getByText(/20:08: phone 1.2 MB.*Not counted, music/)).toBeInTheDocument();
  });

  it("links to the pages that show a problem", () => {
    mockApi({});
    renderPage();
    const section = screen.getByRole("region", { name: "Reddit isn't counted: what to check" });
    expect(within(section).getAllByRole("link", { name: "Devices" })[0]).toHaveAttribute("href", "/devices");
    const nav = screen.getByRole("navigation", { name: "On this page" });
    expect(within(nav).getByRole("link", { name: "Blocking" })).toHaveAttribute("href", "/#blocking");
  });
});

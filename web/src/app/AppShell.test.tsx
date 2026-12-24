import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { SelectedPersonContext } from "@/features/people/selected-person-context";
import { mockApi } from "@/test/render";
import { AppShell } from "./AppShell";

function renderAt(path: string) {
  mockApi({ "GET /api/people": [] });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <SelectedPersonContext value={{ personId: null, setPersonId: vi.fn() }}>
        <MemoryRouter initialEntries={[path]}>
          <AppShell />
        </MemoryRouter>
      </SelectedPersonContext>
    </QueryClientProvider>,
  );
}

describe("AppShell", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("has About as the last page", () => {
    renderAt("/about");
    const links = within(screen.getByRole("navigation", { name: "Main" })).getAllByRole("link");
    expect(links.at(-1)).toHaveTextContent("About");
    expect(links.at(-1)).toHaveAttribute("href", "/about");
    expect(links.at(-1)).toHaveAttribute("aria-current", "page");
  });

  it("gives the Practice page the whole space below the header", () => {
    renderAt("/practice");
    expect(screen.getByRole("main")).toHaveClass("flex-1");
    expect(screen.getByRole("main")).not.toHaveClass("px-4", "max-w-5xl");
  });

  it("widens the About page", () => {
    renderAt("/about/");
    expect(screen.getByRole("main")).not.toHaveClass("max-w-5xl");
    expect(screen.getByRole("navigation", { name: "Main" })).not.toHaveClass("max-w-5xl");
  });

  it("keeps the other pages at their width", () => {
    renderAt("/devices");
    expect(screen.getByRole("main")).toHaveClass("max-w-5xl");
    expect(screen.getByRole("navigation", { name: "Main" })).toHaveClass("max-w-5xl");
  });
});

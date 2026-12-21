import { render, screen } from "@testing-library/react";
import { Timeline } from "./Timeline";

describe("Timeline", () => {
  it("places spans as a share of the day", () => {
    render(
      <Timeline
        dayStart="2026-12-21T00:00:00Z"
        dayEnd="2026-12-22T00:00:00Z"
        rows={[{ label: "Charged", tone: "charged", spans: [{ start: "2026-12-21T06:00:00Z", end: "2026-12-21T12:00:00Z" }] }]}
      />,
    );
    const group = screen.getByRole("group", { name: "Timeline of active minutes" });
    const span = group.querySelector("span.absolute");
    expect(span).toHaveStyle({ left: "25%", width: "25%" });
    expect(screen.getByText("Charged")).toBeInTheDocument();
  });
});

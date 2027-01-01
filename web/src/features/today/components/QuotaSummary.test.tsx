import { render, screen } from "@testing-library/react";
import { QuotaSummary } from "./QuotaSummary";
import type { QuotaState } from "../types";

const base: QuotaState = {
  model: "daily",
  limit_min: 30,
  earned_min: 0,
  allowance_min: 30,
  limit_used: false,
  used_min: 12,
  remaining_min: 18,
  would_block: false,
  blocked_until: null,
  window_start: "2026-12-21T03:00:00Z",
  next_reset: "2026-12-22T03:00:00Z",
};

describe("QuotaSummary", () => {
  it("shows the remaining minutes", () => {
    render(<QuotaSummary quota={base} timeZone="UTC" />);
    expect(screen.getByText("18 min left")).toBeInTheDocument();
    expect(screen.getByText(/Daily quota, resets/)).toBeInTheDocument();
  });

  it("shows when a block would end", () => {
    render(
      <QuotaSummary
        quota={{ ...base, used_min: 31, remaining_min: 0, would_block: true, blocked_until: "2026-12-22T03:00:00Z" }}
        timeZone="UTC"
      />,
    );
    expect(screen.getByText(/Would block until/)).toBeInTheDocument();
  });

  it("measures the use against the allowance and marks the earned part", () => {
    render(<QuotaSummary quota={{ ...base, limit_min: 30, earned_min: 10, allowance_min: 40, used_min: 20, remaining_min: 20 }} timeZone="UTC" />);
    expect(screen.getByText(/^of 40 min/)).toHaveTextContent("of 40 min, 10 earned");
    expect(screen.getByTestId("earned-from")).toHaveStyle({ left: "75%" });
    expect(screen.getByText(/30 min a day plus 10 min earned/)).toBeInTheDocument();
  });

  it("describes a rolling window", () => {
    render(<QuotaSummary quota={{ ...base, model: "rolling", next_reset: null }} timeZone="UTC" />);
    expect(screen.getByText(/Rolling window since/)).toBeInTheDocument();
  });
});

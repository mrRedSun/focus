import { render, screen } from "@testing-library/react";
import { QuotaSummary } from "./QuotaSummary";
import type { QuotaState } from "../types";

const base: QuotaState = {
  model: "daily",
  limit_min: 30,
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

  it("describes a rolling window", () => {
    render(<QuotaSummary quota={{ ...base, model: "rolling", next_reset: null }} timeZone="UTC" />);
    expect(screen.getByText(/Rolling window since/)).toBeInTheDocument();
  });
});

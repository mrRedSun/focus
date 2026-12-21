import { render, screen } from "@testing-library/react";
import { HistoryTable } from "./HistoryTable";
import type { HistoryDay } from "../types";

const day = (date: string, bytes: number, shared: number, sharedMin: number): HistoryDay => ({
  date,
  groups: [
    {
      group_id: 1,
      charged_min: 30,
      active_device_min: 32,
      exempt_min: 0,
      bytes,
      ambiguous_bytes: 0,
      ambiguous_min: 0,
      shared_bytes: shared,
      shared_active_min: sharedMin,
      would_be_blocks: 0,
    },
  ],
});

describe("HistoryTable", () => {
  it("shows the share of data and minutes from the shared address list", () => {
    render(<HistoryTable groupId={1} days={[day("2026-12-21", 4_000_000, 1_000_000, 3), day("2026-12-20", 0, 0, 0)]} />);
    expect(screen.getByText("25% · 3 min")).toBeInTheDocument();
    expect(screen.getByText("– · 0 min")).toBeInTheDocument();
  });
});

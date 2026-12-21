import { addDays, formatBytes, formatMinutes, formatShare, isoDate } from "./format";

describe("format", () => {
  it("formats minutes", () => {
    expect(formatMinutes(0)).toBe("0 min");
    expect(formatMinutes(59)).toBe("59 min");
    expect(formatMinutes(60)).toBe("1 h");
    expect(formatMinutes(95)).toBe("1 h 35 min");
  });

  it("formats bytes with decimal units", () => {
    expect(formatBytes(999)).toBe("999 B");
    expect(formatBytes(300_000)).toBe("300 kB");
    expect(formatBytes(2_500_000)).toBe("2.5 MB");
  });

  it("formats a share as a percentage", () => {
    expect(formatShare(0, 0)).toBe("–");
    expect(formatShare(0, 500)).toBe("0%");
    expect(formatShare(1, 1000)).toBe("<1%");
    expect(formatShare(250, 1000)).toBe("25%");
    expect(formatShare(1000, 1000)).toBe("100%");
  });

  it("formats dates in the given timezone", () => {
    const d = new Date("2026-12-21T23:30:00Z");
    expect(isoDate(d, "UTC")).toBe("2026-12-21");
    expect(isoDate(d, "Europe/Berlin")).toBe("2026-12-22");
  });

  it("adds days across month and DST boundaries", () => {
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
    expect(addDays("2026-03-30", -2)).toBe("2026-03-28");
  });
});

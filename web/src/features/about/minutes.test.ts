import { exampleMinutes, exampleCounted, exampleRules } from "./example";
import { classify, combine, type DeviceVerdict, type Sample } from "./minutes";

// The same cases as internal/activity/activity_test.go and the rules of
// internal/accounting/accounting.go.
const reddit = { ...exampleRules, audio_max_bytes_per_min: 0 };
const video = 5_000_000;
const audio = 1_000_000;
const quiet: Sample = { bytes: 0 };
const letters: Record<DeviceVerdict, string> = { active: "A", exempt: "E", idle: "-" };
const verdicts = (samples: Sample[], rules = exampleRules) => classify(samples, rules).map((v) => letters[v]).join("");

describe("classify", () => {
  it("needs the threshold, which is inclusive", () => {
    expect(verdicts([{ bytes: 299_999 }, { bytes: 300_000 }], reddit)).toBe("-A");
  });

  it("leaves audio-rate minutes out without a recent shared lookup", () => {
    expect(verdicts([{ bytes: 0, shared: true }, { bytes: audio }, { bytes: audio }, { bytes: audio }, { bytes: video }])).toBe("-AAEA");
  });

  it("leaves audio-rate minutes out after a music marker, even with shared lookups", () => {
    expect(verdicts([{ bytes: audio, marker: true, shared: true }, { bytes: audio, shared: true }])).toBe("EE");
  });

  it("lets the marker expire after its window", () => {
    const samples: Sample[] = [{ bytes: audio, marker: true }, ...Array<Sample>(8).fill(quiet), { bytes: audio, shared: true }, { bytes: audio, shared: true }];
    expect(verdicts(samples)).toBe("E--------EA");
  });

  it("always counts above the band, which includes its top", () => {
    expect(verdicts([{ bytes: 2_000_000, marker: true }, { bytes: 2_000_001 }])).toBe("EA");
  });

  it("has no exemption when the band is off", () => {
    expect(verdicts([{ bytes: audio, marker: true }, { bytes: audio }], reddit)).toBe("AA");
  });
});

describe("combine", () => {
  it("counts a minute on two devices once and fills gaps up to the limit", () => {
    const phone: DeviceVerdict[] = ["active", "active", "idle", "exempt", "active", "idle", "idle", "idle", "active"];
    const laptop: DeviceVerdict[] = phone.map((_, m) => (m === 1 ? "active" : "idle"));
    expect(combine([phone, laptop], 2)).toEqual(["active", "active", "bridged", "bridged", "active", "idle", "idle", "idle", "active"]);
  });

  it("handles no devices", () => {
    expect(combine([], 2)).toEqual([]);
  });
});

describe("worked example", () => {
  // The text in MinutesSection explains these minutes: change both together.
  it("has the verdicts the page explains", () => {
    expect(exampleMinutes.map((m) => `${m.time} ${m.verdict}`)).toEqual([
      "20:00 active",
      "20:01 active",
      "20:02 bridged",
      "20:03 bridged",
      "20:04 active",
      "20:05 idle",
      "20:06 idle",
      "20:07 idle",
      "20:08 exempt",
      "20:09 exempt",
      "20:10 exempt",
      "20:11 active",
    ]);
    expect(exampleCounted).toBe(6);
  });
});

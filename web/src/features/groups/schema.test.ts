import { emptyGroup, groupSchema, toInput, type GroupForm } from "./schema";

function errors(f: GroupForm): Record<string, string> {
  const res = groupSchema.safeParse(f);
  if (res.success) return {};
  return Object.fromEntries(res.error.issues.map((i) => [i.path.join("."), i.message]));
}

const valid: GroupForm = { ...emptyGroup, name: "News", domains: [{ suffix: "news.example", class: "strong" }] };

describe("groupSchema", () => {
  it("starts a new group with up to 5 minutes per game, 5 rewarded games a day", () => {
    expect(emptyGroup.reward).toEqual({ minutes: 5, rounds: 5 });
  });

  it("accepts a valid daily group", () => {
    expect(errors(valid)).toEqual({});
  });

  it("rejects bad domains and duplicates", () => {
    const e = errors({
      ...valid,
      domains: [
        { suffix: "news.example", class: "strong" },
        { suffix: "News.Example.", class: "shared" },
        { suffix: "bad domain", class: "strong" },
      ],
    });
    expect(e["domains.1.suffix"]).toBe("Listed twice");
    expect(e["domains.2.suffix"]).toBe("Not a domain name");
  });

  it("defaults to shadow mode and knows only the two modes", () => {
    expect(emptyGroup.mode).toBe("shadow");
    expect(errors({ ...valid, mode: "enforce" })).toEqual({});
    expect(errors({ ...valid, mode: "block" as "enforce" }).mode).toBeDefined();
  });

  it("accepts every domain class", () => {
    for (const c of ["strong", "shared", "exempt_marker", "cohosted"] as const) {
      expect(errors({ ...valid, domains: [{ suffix: "news.example", class: c }] })).toEqual({});
    }
    expect(errors({ ...valid, domains: [{ suffix: "news.example", class: "weak" as "strong" }] })["domains.0.class"]).toBeDefined();
  });

  it("checks the daily reset time only for daily quotas", () => {
    expect(errors({ ...valid, quota: { ...valid.quota, reset_at: "25:00" } })["quota.reset_at"]).toBe("Use HH:MM");
    expect(errors({ ...valid, quota: { ...valid.quota, model: "rolling", reset_at: "" } })).toEqual({});
  });

  it("checks rolling windows", () => {
    const e = errors({ ...valid, quota: { model: "rolling", limit_min: 90, reset_at: "", window_min: 60, block_min: 0 } });
    expect(e["quota.limit_min"]).toBe("Must not exceed the window");
    expect(e["quota.block_min"]).toBe("1 to 10080 minutes");
  });

  it("requires the audio band to be off or above the active threshold", () => {
    const e = errors({ ...valid, detection: { ...valid.detection, audio_max_bytes_per_min: 1000 } });
    expect(e["detection.audio_max_bytes_per_min"]).toBeDefined();
  });

  it("drops the fields of the unselected model", () => {
    expect(toInput(valid).quota).toMatchObject({ model: "daily", reset_at: "04:00", window_min: 0, block_min: 0 });
    const rolling = toInput({ ...valid, quota: { ...valid.quota, model: "rolling" } });
    expect(rolling.quota).toMatchObject({ model: "rolling", reset_at: "", window_min: 60, block_min: 30 });
  });
});

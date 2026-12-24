import { optionScale, settleMs, takesInput } from "./input";

describe("takesInput", () => {
  it("ignores the second tap of a choice, on the next question of any kind", () => {
    expect(takesInput("choice", "choice", 120)).toBe(false);
    expect(takesInput("number", "choice", 120)).toBe(false);
    expect(takesInput("choice", "number", 120)).toBe(false);
    expect(takesInput("choice", undefined, 120)).toBe(false);
    expect(takesInput("choice", "choice", settleMs)).toBe(true);
  });

  it("lets the player type the next product at once", () => {
    expect(takesInput("number", "number", 0)).toBe(true);
    expect(takesInput("number", undefined, 0)).toBe(true);
  });
});

describe("optionScale", () => {
  it("writes all options alike, smaller for long words and long names", () => {
    expect(optionScale(["Chad", "Mali", "Peru", "Fiji"])).toBe(1);
    expect(optionScale(["Chad", "Sri Jayawardenepura Kotte"])).toBeCloseTo(13 / 15);
    expect(optionScale(["Chad", "Saint Vincent and the Grenadines"])).toBeCloseTo(0.83);
  });
});

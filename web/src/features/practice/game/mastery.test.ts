import type { Level, MasteryCell } from "../api";
import { byRegion, countLevels } from "./mastery";

const cell = (label: string, region: string, level: Level): MasteryCell => ({ fact: label, label, answer: label, region, level, attempts: 1, wrong: 0, avg_ms: 1000 });
const cells = [cell("Togo", "Africa", "new"), cell("Åland", "Europe", "good"), cell("Chad", "Africa", "mastered"), cell("Benin", "Africa", "new")];

it("sorts countries into regions by name", () => {
  expect(byRegion(cells).map((r) => [r.name, r.cells.map((c) => c.label)])).toEqual([
    ["Africa", ["Benin", "Chad", "Togo"]],
    ["Europe", ["Åland"]],
  ]);
});

it("counts the levels", () => {
  expect(countLevels(cells)).toEqual({ new: 2, learning: 0, good: 1, mastered: 1 });
});

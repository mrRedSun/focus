import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";

afterEach(() => {
  cleanup();
});

// jsdom has no media queries: tests see a light screen without preferences
// unless they set their own answers.
window.matchMedia ??= (media) =>
  Object.assign(new EventTarget(), { media, matches: false, onchange: null, addListener: () => undefined, removeListener: () => undefined }) as MediaQueryList;

// Nor can it draw; the page has to work without a picture anyway.
HTMLCanvasElement.prototype.getContext = () => null;

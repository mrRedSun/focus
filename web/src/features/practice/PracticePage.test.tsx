import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { SelectedPersonContext } from "@/features/people/selected-person-context";
import type { AnswerResult, GameProgress, GamesOverview, MasteryCell, Round } from "./api";
import { answerResult, capitalRound, doneResult, flagAddress, flagRound, round, starSteps, wrongResult } from "./fixtures";
import { settleMs } from "./game/input";
import { PracticePage } from "./PracticePage";

const progress = (name: GameProgress["name"], total: number, mastered: number): GameProgress => ({ name, total, mastered, good: 6, learning: 5, new: total - mastered - 11 });

const status = (over: Partial<GamesOverview["eligibility"]> = {}, active: Round | null = null): GamesOverview => ({
  eligibility: {
    rewardable: true,
    reason: "",
    group_name: "Reddit",
    reward_min: 5,
    rounds_today: 1,
    max_rounds: 5,
    blocked_until: "2026-12-22T03:00:00Z",
    stars: starSteps,
    ...over,
  },
  active,
  games: [progress("multiplication", 77, 30), progress("flags", 195, 4), progress("capitals", 192, 0), progress("mixed", 464, 34)],
});

const product = (fact: string, level: MasteryCell["level"], attempts: number, wrong: number): MasteryCell => ({ fact, level, attempts, wrong, avg_ms: 5000, label: fact, answer: "", region: "" });
const country = (label: string, answer: string, region: string, level: MasteryCell["level"]): MasteryCell => ({ fact: label, label, answer, region, level, attempts: 2, wrong: 1, avg_ms: 3000 });

const mastery: Record<string, MasteryCell[]> = {
  multiplication: [product("7x8", "learning", 3, 2), product("3x3", "mastered", 4, 0), product("6x11", "good", 2, 0), product("4x19", "learning", 1, 1)],
  flags: [country("Togo", "Togo", "Africa", "mastered"), country("Chad", "Chad", "Africa", "new"), country("Peru", "Peru", "Americas", "good")],
  capitals: [country("Togo", "Lomé", "Africa", "mastered")],
};

interface Call {
  method: string;
  path: string;
  body: unknown;
}

interface Api {
  status?: GamesOverview;
  first?: Round;
  /** The start call is refused with this message. */
  lostAtStart?: string;
  answers?: (AnswerResult | { status: number; message: string })[];
}

/** The game API with one prepared reply per answer. The start call returns the clock of the current question. */
function mockGame({ status: st = status(), first = round, answers = [], lostAtStart }: Api = {}) {
  const calls: Call[] = [];
  let current = st.active ?? first;
  const reply = (body: unknown, code = 200) => Promise.resolve(new Response(JSON.stringify(body), { status: code }));
  vi.stubGlobal(
    "fetch",
    vi.fn((path: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ method, path, body: typeof init?.body === "string" ? JSON.parse(init.body) : undefined });
      if (path === "/api/me") return reply({ timezone: "UTC" });
      if (path.startsWith("/api/games?")) return reply(st);
      const known = /^\/api\/games\/(\w+)\?/.exec(path)?.[1];
      if (known) return reply({ ...st, mastery: mastery[known] ?? [] });
      if (path.endsWith("/rounds")) return reply(first);
      if (path.endsWith("/start") && lostAtStart) return reply({ error: { code: "conflict", message: lostAtStart } }, 409);
      if (path.endsWith("/start")) return reply({ ...current, remaining_ms: current.limit_ms });
      if (path.endsWith("/abandon")) return reply({ status: "abandoned" });
      if (path.endsWith("/answers")) {
        const next = answers.shift();
        if (next && "message" in next) return reply({ error: { code: "conflict", message: next.message } }, next.status);
        if (next) {
          current = next.round;
          return reply(next);
        }
      }
      return reply({ error: { code: "not_found", message: path } }, 404);
    }),
  );
  return { calls, sent: () => calls.filter((c) => c.path.endsWith("/answers")).map((c) => c.body) };
}

function renderPage(address = "/practice?group=1") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <SelectedPersonContext.Provider value={{ personId: 7, setPersonId: vi.fn() }}>
        <MemoryRouter initialEntries={[address]}>
          <PracticePage />
        </MemoryRouter>
      </SelectedPersonContext.Provider>
    </QueryClientProvider>,
  );
}

async function start() {
  await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
  return screen.findByLabelText(/^Answer to/);
}

const result = () => screen.getByRole("status");

const options = (name: RegExp | string = /./) => screen.getByRole("group", { name });
const option = (name: string) => screen.getByRole("button", { name: new RegExp(name) });

/** Until the question on screen takes a tap: a double tap ends before that. */
const settle = () => act(() => new Promise((r) => setTimeout(r, settleMs + 20)));

/** A finger that lands and leaves. */
function tap(el: Element) {
  fireEvent.pointerDown(el, { button: 0 });
  fireEvent.click(el, { detail: 1 });
}

describe("PracticePage", () => {
  /** The addresses of the pictures the page loaded, and how loading ends. */
  let pictures: string[];
  let load: () => Promise<void>;

  beforeEach(() => {
    pictures = [];
    load = () => Promise.resolve();
    // jsdom loads no images.
    HTMLImageElement.prototype.decode = function decode(this: HTMLImageElement) {
      pictures.push(new URL(this.src).pathname);
      return load();
    };
  });

  afterEach(() => {
    Reflect.deleteProperty(HTMLImageElement.prototype, "decode");
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  describe("start", () => {
    it("says what a game can earn and which score earns it", async () => {
      mockGame();
      renderPage();
      expect(await screen.findByText("Earn up to 5 min more of Reddit")).toBeInTheDocument();
      expect(screen.getByText(/1 of 5 rewarded games used today/)).toBeInTheDocument();
      const steps = within(screen.getByRole("list", { name: "What a score earns" })).getAllByRole("listitem");
      expect(steps.map((s) => s.textContent)).toEqual(["1 star:40%1 min", "2 stars:50%2 min", "3 stars:60%3 min", "4 stars:70%4 min", "5 stars:85%5 min"]);
    });

    it("offers four games with what is mastered of each", async () => {
      const api = mockGame({ first: capitalRound });
      renderPage();
      const games = await screen.findAllByRole("radio");
      expect(games.map((g) => g.getAttribute("aria-label"))).toEqual(["Multiplication", "Flags", "Capitals", "Mixed"]);
      expect(screen.getByRole("radio", { name: "Flags" })).toHaveAccessibleDescription("4 of 195 mastered");
      expect(screen.getByRole("radio", { name: "Multiplication" })).toBeChecked();
      await userEvent.click(screen.getByRole("radio", { name: "Capitals" }));
      expect(screen.getByText(/See a country, tap its capital/)).toBeInTheDocument();
      await userEvent.click(screen.getByRole("button", { name: "Start the game" }));
      expect(await screen.findByRole("group", { name: "Ukraine: what is the capital?" })).toBeInTheDocument();
      expect(api.calls.find((c) => c.path.endsWith("/rounds"))).toMatchObject({ path: "/api/games/capitals/rounds", body: { person_id: 7, group_id: 1 } });
    });

    it("offers the last game first, and the one the address names before that", async () => {
      mockGame({ first: capitalRound });
      const first = renderPage("/practice?game=capitals");
      await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
      await screen.findByRole("group", { name: /Ukraine/ });
      first.unmount();
      const second = renderPage();
      expect(await screen.findByRole("radio", { name: "Capitals" })).toBeChecked();
      second.unmount();
      renderPage("/practice?group=1&game=flags");
      expect(await screen.findByRole("radio", { name: "Flags" })).toBeChecked();
    });

    it("says how long a game is", async () => {
      mockGame();
      renderPage();
      expect(await screen.findByText(/Three rounds of six walls\./)).toBeInTheDocument();
    });

    it("starts the chosen game with Enter", async () => {
      const api = mockGame({ first: flagRound });
      renderPage("/practice?group=1&game=flags");
      (await screen.findByRole("radio", { name: "Flags" })).focus();
      await userEvent.keyboard("{Enter}");
      await waitFor(() => { expect(api.calls.some((c) => c.path === "/api/games/flags/rounds")).toBe(true); });
    });

    it("shows what is known by region, and the three games for the mixed one", async () => {
      mockGame();
      renderPage("/practice?game=capitals");
      const africa = within(await screen.findByRole("region", { name: "Africa" }));
      expect(africa.getByText("1 of 1 mastered")).toBeInTheDocument();
      expect(africa.getByRole("listitem")).toHaveTextContent("Togo Lomé: Mastered");
      await userEvent.click(screen.getByRole("radio", { name: "Flags" }));
      expect(await screen.findByRole("region", { name: "Americas" })).toHaveTextContent("Peru: Good");
      expect(screen.getByRole("region", { name: "Africa" })).toHaveTextContent("1 of 2 mastered");
      await userEvent.click(screen.getByRole("radio", { name: "Mixed" }));
      const summary = screen.getByRole("region", { name: "Your three games" });
      expect(summary).toHaveTextContent(/Multiplication30 of 77 mastered.*Flags4 of 195 mastered.*Capitals0 of 192 mastered/);
    });

    it("says when a game is practice only", async () => {
      mockGame({ status: status({ rewardable: false, reason: "cap_reached" }) });
      renderPage();
      expect(await screen.findByText("Practice only: this game earns no minutes")).toBeInTheDocument();
      expect(screen.getByText(/All 5 rewarded games for today are used/)).toBeInTheDocument();
    });

    it("shows the times tables with their answers between games only", async () => {
      mockGame();
      renderPage();
      const grid = await screen.findByRole("table", { name: "Round 1: 3 to 9" });
      expect(within(grid).getAllByRole("cell")).toHaveLength(49);
      expect(within(grid).getByLabelText("7 × 8: Learning")).toHaveTextContent("56");
      expect(within(grid).getByLabelText("8 × 7: Learning")).toBeInTheDocument();
      expect(within(grid).getByLabelText("9 × 9: Not asked yet")).toBeInTheDocument();
      const second = within(screen.getByRole("table", { name: "Round 2: 10 to 12 times 3 to 9" }));
      expect(second.getAllByRole("cell")).toHaveLength(21);
      expect(second.getByLabelText("11 × 6: Good")).toHaveTextContent("66");
      const third = within(screen.getByRole("table", { name: "Round 3: 3 to 6 times 13 to 19" }));
      expect(third.getAllByRole("cell")).toHaveLength(28);
      expect(third.getByLabelText("4 × 19: Learning")).toHaveTextContent("76");
      await start();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    });
  });

  describe("play", () => {
    it("plays with the keyboard and with taps, and says each result once", async () => {
      const api = mockGame({
        answers: [answerResult(), answerResult({ prompt: "4 × 9", points: 100, speed_points: 50, round: { ...round, seq: 3, prompt: "5 × 5", stage_correct: 2, score: 180 } })],
      });
      renderPage();
      expect(await start()).toHaveFocus();
      await userEvent.keyboard("56{Enter}");
      expect(await screen.findByLabelText("Answer to 4 × 9")).toHaveValue("");
      expect(result()).toHaveTextContent("Right! 80 points. Next: 4 × 9");
      expect(screen.getAllByText(/Right!/)).toHaveLength(1);

      const pad = within(screen.getByRole("group", { name: "Number pad" }));
      for (const key of ["3", "7", "Delete", "6", "OK"]) await userEvent.click(pad.getByRole("button", { name: key }));
      expect(await screen.findByLabelText("Answer to 5 × 5")).toBeInTheDocument();
      expect(result()).toHaveTextContent("Right! 100 points. 2 in a row. Next: 5 × 5");
      expect(api.sent()).toEqual([
        { seq: 1, answer: "56" },
        { seq: 2, answer: "36" },
      ]);
      expect(screen.getByRole("progressbar", { name: "Walls broken in this round" })).toHaveAttribute("aria-valuenow", "2");
      expect(screen.getByRole("progressbar", { name: "Score on the way to five stars" })).toHaveAttribute("aria-valuetext", "180 points, 0 stars");
      expect(screen.getByText("540 to star 1: +1 min")).toBeInTheDocument();
    });

    it("shows the right answer after a mistake, and keeps what is typed meanwhile", async () => {
      const api = mockGame({ answers: [wrongResult(), answerResult()] });
      renderPage();
      await start();
      await userEvent.keyboard("55{Enter}");
      expect(await screen.findByText("The wall holds")).toBeInTheDocument();
      expect(result()).toHaveTextContent("Not quite. 7 × 8 = 56. It comes back later, without a clock: your chance to fix it. Next: 4 × 9");
      expect(screen.getByText("1 to fix")).toBeInTheDocument();
      // The next question's clock waits until the missed one was read.
      expect(api.calls.some((c) => c.path.endsWith("/questions/2/start"))).toBe(false);
      await userEvent.keyboard("36");
      expect(screen.queryByText("The wall holds")).not.toBeInTheDocument();
      expect(screen.getByLabelText("Answer to 4 × 9")).toHaveValue("36");
      await waitFor(() => { expect(api.calls.some((c) => c.path.endsWith("/questions/2/start"))).toBe(true); });
      await userEvent.keyboard("{Enter}");
      await waitFor(() => { expect(api.sent()[1]).toEqual({ seq: 2, answer: "36" }); });
    });

    it("asks a returning question without a clock", async () => {
      const api = mockGame({ status: status({}, { ...round, limit_ms: null, full_speed_ms: null, seq: 5, stage_correct: 3 }) });
      renderPage();
      await userEvent.click(await screen.findByRole("button", { name: "Continue" }));
      expect(await screen.findByText("No clock. Fix it!")).toBeInTheDocument();
      expect(screen.queryByRole("timer")).not.toBeInTheDocument();
      expect(api.calls.some((c) => c.path.endsWith("/start"))).toBe(false);
    });

    it("counts a question as missed when the server's clock runs out", async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
      const api = mockGame({ answers: [wrongResult({ timed_out: true })] });
      renderPage();
      await start();
      await act(() => vi.advanceTimersByTimeAsync(7900));
      expect(api.sent()).toEqual([]);
      await act(() => vi.advanceTimersByTimeAsync(600));
      expect(api.sent()).toEqual([{ seq: 1, answer: "", timed_out: true }]);
      expect(await screen.findByText("Out of time!")).toBeInTheDocument();
      expect(result()).toHaveTextContent(/^Time is up\. 7 × 8 = 56\./);
    });

    it("keeps the answer when it could not be sent", async () => {
      mockGame({ answers: [{ status: 503, message: "no database" }] });
      renderPage();
      const input = await start();
      await userEvent.keyboard("56{Enter}");
      expect(await screen.findByRole("alert")).toHaveTextContent("no database. Press OK to try again.");
      expect(input).toHaveValue("56");
    });

    it("goes back to the start when the game moved on elsewhere", async () => {
      mockGame({ answers: [{ status: 409, message: "the round expired" }] });
      renderPage();
      await start();
      await userEvent.keyboard("56{Enter}");
      expect(await screen.findByText("the round expired")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Start the game" })).toBeInTheDocument();
    });

    it("goes back to the start when the server refuses the clock of an old game", async () => {
      const api = mockGame({ lostAtStart: "the rules changed" });
      renderPage();
      await start();
      expect(await screen.findByText("the rules changed")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Start the game" })).toBeInTheDocument();
      expect(api.sent()).toEqual([]);
    });

    it("asks once more before giving up", async () => {
      const api = mockGame();
      renderPage();
      await start();
      await userEvent.click(screen.getByRole("button", { name: "Give up this game" }));
      expect(api.calls.some((c) => c.path.endsWith("/abandon"))).toBe(false);
      await userEvent.click(screen.getByRole("button", { name: "Really give up?" }));
      expect(await screen.findByText("Game given up.")).toBeInTheDocument();
    });
  });

  describe("flags and capitals", () => {
    const flag2 = { ...flagRound, seq: 2, options: ["Togo", "Cuba", "Laos", "Oman"], image: flagAddress(2), correct: 1, stage_correct: 1, score: 90 };
    const right = answerResult({ prompt: flagRound.prompt, expected: "Chad", round: flag2 });
    const missed = wrongResult({ prompt: flagRound.prompt, expected: "Chad", round: { ...flag2, correct: 0, stage_correct: 0, score: 0, wrong: 1, retry: 1 } });

    const startFlags = async () => {
      renderPage("/practice?group=1&game=flags");
      await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
      await screen.findByAltText("The flag in question");
    };

    it("answers with one tap or one key", async () => {
      const api = mockGame({ first: flagRound, answers: [right, right] });
      await startFlags();
      expect(within(options()).getAllByRole("button").map((b) => b.querySelector("b")?.textContent)).toEqual(["Mali", "Chad", "Peru", "Fiji"]);
      await settle();
      tap(option("Chad"));
      await screen.findByText("Cuba");
      expect(result()).toHaveTextContent("Right! 80 points. Next: Which country's flag is this?");
      await settle();
      await userEvent.keyboard("3");
      await waitFor(() => { expect(api.sent()).toEqual([{ seq: 1, answer: "Chad" }, { seq: 2, answer: "Laos" }]); });
    });

    it("does not take the second tap of a double tap for the next question", async () => {
      const api = mockGame({ first: flagRound, answers: [right] });
      await startFlags();
      await settle();
      tap(option("Chad"));
      tap(option("Chad"));
      tap(await screen.findByRole("button", { name: /Cuba/ }));
      await userEvent.keyboard("2");
      expect(api.sent()).toEqual([{ seq: 1, answer: "Chad" }]);
    });

    it("shows the right one next to the flag after a miss, also when tapped twice", async () => {
      const api = mockGame({ first: flagRound, answers: [missed] });
      await startFlags();
      await settle();
      tap(option("Peru"));
      await screen.findByText("The wall holds");
      tap(option("Peru"));
      expect(screen.getByText("The wall holds")).toBeInTheDocument();
      expect(option("Chad")).toHaveAttribute("data-state", "right");
      expect(option("Peru")).toHaveAttribute("data-state", "wrong");
      expect(screen.getByAltText("The flag in question")).toHaveAttribute("src", flagAddress(1));
      expect(result()).toHaveTextContent("Not quite. The answer is Chad.");
      await settle();
      tap(option("Mali"));
      expect(await screen.findByText("Cuba")).toBeInTheDocument();
      expect(screen.getByAltText("The flag in question")).toHaveAttribute("src", flagAddress(2));
      expect(api.sent()).toHaveLength(1);
    });

    it("starts the clock, and shows the options, only with the flag", async () => {
      let arrive = () => {};
      load = () => new Promise((resolve) => { arrive = resolve; });
      const api = mockGame({ first: flagRound });
      renderPage("/practice?group=1&game=flags");
      await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
      await waitFor(() => { expect(pictures).toEqual([flagAddress(1)]); });
      await settle();
      expect(options()).toHaveAttribute("data-ready", "false");
      await userEvent.keyboard("2");
      expect(screen.queryByAltText("The flag in question")).not.toBeInTheDocument();
      expect(api.calls.some((c) => c.path.endsWith("/start"))).toBe(false);
      arrive();
      expect(await screen.findByAltText("The flag in question")).toBeInTheDocument();
      await waitFor(() => { expect(api.calls.some((c) => c.path.endsWith("/questions/1/start"))).toBe(true); });
      expect(api.sent()).toEqual([]);
    });

    it("loads the next flag while a missed one is read", async () => {
      mockGame({ first: flagRound, answers: [missed] });
      await startFlags();
      await settle();
      tap(option("Peru"));
      await screen.findByText("The wall holds");
      expect(pictures).toEqual([flagAddress(1), flagAddress(2)]);
    });

    it("offers to load a flag again", async () => {
      load = () => Promise.reject(new Error("offline"));
      mockGame({ first: flagRound });
      renderPage("/practice?group=1&game=flags");
      await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
      const again = await screen.findByRole("button", { name: "Try again" }, { timeout: 3000 });
      expect(pictures).toHaveLength(3);
      load = () => Promise.resolve();
      await userEvent.click(again);
      expect(await screen.findByAltText("The flag in question")).toBeInTheDocument();
    });

    it("asks for a capital and teaches it", async () => {
      const next = { ...capitalRound, seq: 2, prompt: "Peru", options: ["Lima", "Quito", "Sucre", "Havana"], wrong: 1, retry: 1 };
      const api = mockGame({ first: capitalRound, answers: [wrongResult({ prompt: "Ukraine", expected: "Kyiv", round: next }), answerResult({ prompt: "Peru", round: { ...next, seq: 3 } })] });
      renderPage("/practice?game=capitals");
      await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
      await screen.findByRole("group", { name: "Ukraine: what is the capital?" });
      await settle();
      await userEvent.keyboard("4");
      expect(await screen.findByText("The wall holds")).toBeInTheDocument();
      expect(result()).toHaveTextContent("Not quite. Ukraine: Kyiv. It comes back later, without a clock: your chance to fix it. Next: Peru: what is the capital?");
      await settle();
      await userEvent.keyboard("1");
      expect(await screen.findByRole("group", { name: "Peru: what is the capital?" })).toBeInTheDocument();
      expect(screen.getByText("Kyiv")).toBeInTheDocument();
      await settle();
      await userEvent.keyboard("1");
      await waitFor(() => { expect(api.sent()).toEqual([{ seq: 1, answer: "Riga" }, { seq: 2, answer: "Lima" }]); });
    });

    it("names no country in the page before the answer, apart from the four options", async () => {
      mockGame({ first: flagRound });
      await startFlags();
      const page = document.body.cloneNode(true) as HTMLElement;
      page.querySelectorAll(".ar-option b").forEach((b) => { b.remove(); });
      for (const name of flagRound.options) expect(page.innerHTML).not.toContain(name);
      expect(pictures).toEqual([flagAddress(1)]);
    });
  });

  describe("mixed", () => {
    const mixed = (r: Round, seq: number): Round => ({ ...r, game: "mixed", seq });

    it("changes between typed and tapped answers", async () => {
      const api = mockGame({
        first: mixed(round, 1),
        answers: [
          answerResult({ round: mixed({ ...flagRound, image: flagAddress(2) }, 2) }),
          answerResult({ prompt: flagRound.prompt, expected: "Chad", round: mixed({ ...round, prompt: "4 × 9" }, 3) }),
          wrongResult({ prompt: "4 × 9", expected: "36", round: mixed(capitalRound, 4) }),
        ],
      });
      renderPage("/practice?group=1&game=mixed");
      expect(await start()).toHaveFocus();
      expect(document.querySelector(".ar-turn")).toHaveAttribute("data-turned", "true");
      await userEvent.keyboard("56{Enter}");
      await screen.findByAltText("The flag in question");
      expect(options()).toHaveFocus();
      await settle();
      await userEvent.keyboard("22");
      // The second key is not the first digit of the product.
      const field = await screen.findByLabelText("Answer to 4 × 9");
      expect(field).toHaveFocus();
      expect(field).toHaveValue("");
      await settle();
      await userEvent.keyboard("35{Enter}");
      expect(await screen.findByText("The wall holds")).toBeInTheDocument();
      // Digits for the missed product do not answer the next question.
      await userEvent.keyboard("1");
      expect(await screen.findByRole("group", { name: "Ukraine: what is the capital?" })).toBeInTheDocument();
      expect(api.sent()).toEqual([{ seq: 1, answer: "56" }, { seq: 2, answer: "Chad" }, { seq: 3, answer: "35" }]);
    });
  });

  describe("a game in progress", () => {
    const waiting = { ...flagRound, seq: 10, stage: 2, stage_correct: 3, correct: 9, score: 640 };

    it("goes on where it was", async () => {
      const api = mockGame({ status: status({}, waiting) });
      renderPage();
      expect(await screen.findByRole("radio", { name: "Flags" })).toBeChecked();
      expect(screen.getByText("Round 2 of 3 is waiting. No clock runs until you go on.")).toBeInTheDocument();
      await userEvent.click(screen.getByRole("button", { name: "Continue" }));
      expect(await screen.findByAltText("The flag in question")).toBeInTheDocument();
      expect(api.calls.some((c) => c.path.endsWith("/rounds"))).toBe(false);
    });

    it("says that another game ends it", async () => {
      const api = mockGame({ status: status({}, waiting) });
      renderPage();
      await userEvent.click(await screen.findByRole("radio", { name: "Multiplication" }));
      const go = screen.getByRole("button", { name: "Start the game" });
      expect(go).toHaveAccessibleDescription("Starting Multiplication ends your Flags game with 640 points.");
      await userEvent.click(go);
      expect(await screen.findByLabelText("Answer to 7 × 8")).toBeInTheDocument();
      expect(api.calls.some((c) => c.path === "/api/games/multiplication/rounds")).toBe(true);
    });

    it("hides what would help to answer it", async () => {
      const api = mockGame({ status: status({}, { ...waiting, ...capitalRound }) });
      renderPage();
      expect(await screen.findByRole("region", { name: "Your three games" })).toBeInTheDocument();
      expect(api.calls.some((c) => c.path.startsWith("/api/games/capitals?"))).toBe(false);
    });

    it("goes on at once when its clock runs, unless the address asks for another game", async () => {
      mockGame({ status: status({}, { ...waiting, remaining_ms: 4000 }) });
      const first = renderPage();
      expect(await screen.findByAltText("The flag in question")).toBeInTheDocument();
      first.unmount();
      renderPage("/practice?group=1&game=mixed");
      expect(await screen.findByRole("radio", { name: "Mixed" })).toBeChecked();
    });
  });

  describe("rounds", () => {
    it("stops between two rounds until the player goes on", async () => {
      const second = { ...round, seq: 7, prompt: "11 × 6", stage: 2, correct: 6, score: 530, limit_ms: 10_000 };
      const api = mockGame({ first: { ...round, seq: 6, stage_correct: 5, correct: 5, score: 450 }, answers: [answerResult({ round: second })] });
      renderPage();
      await start();
      await userEvent.keyboard("56{Enter}");
      const next = await screen.findByRole("button", { name: "Start round 2" });
      expect(next).toHaveFocus();
      expect(next).toHaveAccessibleDescription(/Round 1 cleared\. \+80 points\. Not one miss\..*concrete walls\. 3 to 9 times 10 to 12\. 10 seconds a wall\./);
      expect(api.calls.some((c) => c.path.endsWith("/questions/7/start"))).toBe(false);
      await userEvent.click(next);
      expect(await screen.findByLabelText("Answer to 11 × 6")).toHaveFocus();
      expect(screen.getByText("Round 2 of 3")).toBeInTheDocument();
    });

    it("waits for the player when a game is continued", async () => {
      mockGame({ status: status({}, { ...round, prompt: "6 × 6", seq: 4, stage_correct: 3 }) });
      renderPage();
      await userEvent.click(await screen.findByRole("button", { name: "Continue" }));
      expect(await screen.findByLabelText("Answer to 6 × 6")).toBeInTheDocument();
      expect(screen.getByRole("progressbar", { name: "Walls broken in this round" })).toHaveAttribute("aria-valuenow", "3");
    });
  });

  describe("result", () => {
    const last = { ...round, stage: 3, stage_correct: 5, seq: 20, correct: 17 };
    const finish = async (res: AnswerResult, first = last) => {
      mockGame({ first, answers: [res] });
      renderPage();
      await start();
      expect(screen.getByText("Last wall")).toBeInTheDocument();
      await userEvent.keyboard("56{Enter}");
      return (await screen.findByRole("heading", { level: 1 })).textContent;
    };

    it.each([
      [3, "Great escape. 1170 points, 3 of 5 stars. You earned 3 min. Added to your allowance. Only minutes you really use count.", "90 points short of star 4."],
      [5, "Total demolition. 1620 points, 5 of 5 stars. You earned 5 min. Added to your allowance. Only minutes you really use count.", null],
    ])("turns %i stars into minutes", async (stars, heading, missing) => {
      expect(await finish(doneResult(stars))).toContain(heading);
      if (missing) expect(screen.getByText(missing)).toBeInTheDocument();
      else expect(screen.queryByText(/points short/)).not.toBeInTheDocument();
      expect(screen.getByText("Longest combo")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Play again" })).toHaveFocus();
    });

    it("is kind about no stars and says what was missing", async () => {
      expect(await finish(doneResult(0))).toBe("The wall held. 540 points, 0 of 5 stars. No minutes this time, and no rewarded game used up.");
      expect(screen.getByText(/Only 180 points short of the first star/)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Play again" })).toBeInTheDocument();
    });

    it("leads back to the choice of games", async () => {
      await finish(doneResult(3));
      await userEvent.click(screen.getByRole("button", { name: "Choose a game" }));
      expect(await screen.findByRole("radio", { name: "Multiplication" })).toBeChecked();
    });

    it("celebrates a practice game and says that it earned nothing", async () => {
      const res = doneResult(3);
      const heading = await finish({ ...res, result: { score: 1170, max_score: 1800, stars: 3, max_stars: 5, earned_min: 0 }, no_reward: "not_blocked", round: { ...res.round, rewarded: false } }, { ...last, rewarded: false });
      expect(heading).toContain("3 of 5 stars. Practice game: no minutes earned.");
      expect(heading).not.toContain("You earned");
    });
  });

  describe("preferences", () => {
    it("remembers the sound switch, which is off at first", async () => {
      mockGame();
      const { unmount } = renderPage();
      const off = await screen.findByRole("switch", { name: "Sound" });
      expect(off).not.toBeChecked();
      await userEvent.click(off);
      expect(off).toBeChecked();
      unmount();
      renderPage();
      expect(await screen.findByRole("switch", { name: "Sound" })).toBeChecked();
    });

    it.each([
      ["moves", false],
      ["stands still with reduced motion", true],
    ])("%s", async (_, reduce) => {
      vi.spyOn(window, "matchMedia").mockImplementation(
        (media) => Object.assign(new EventTarget(), { media, matches: reduce && media.includes("reduced-motion") }) as unknown as MediaQueryList,
      );
      const animate = vi.fn(() => ({ cancel: vi.fn() }));
      Element.prototype.animate = animate as unknown as Element["animate"];
      try {
        mockGame({ answers: [wrongResult(), answerResult()] });
        renderPage();
        await start();
        await userEvent.keyboard("55{Enter}");
        await screen.findByText("The wall holds");
        // The story is the same: the right answer and the announcement are there.
        expect(result()).toHaveTextContent("7 × 8 = 56");
        const moved = (animate.mock.contexts as unknown as Element[]).filter((el) => !el.classList.contains("ar-fuse-burnt"));
        if (reduce) expect(moved).toEqual([]);
        else expect(moved.length).toBeGreaterThan(3);
      } finally {
        Reflect.deleteProperty(Element.prototype, "animate");
      }
    });

    it("answers a flag without any movement when motion is reduced", async () => {
      vi.spyOn(window, "matchMedia").mockImplementation(
        (media) => Object.assign(new EventTarget(), { media, matches: media.includes("reduced-motion") }) as unknown as MediaQueryList,
      );
      const animate = vi.fn(() => ({ cancel: vi.fn() }));
      Element.prototype.animate = animate as unknown as Element["animate"];
      try {
        const api = mockGame({ first: flagRound, answers: [wrongResult({ expected: "Chad", round: { ...flagRound, seq: 2, image: flagAddress(2) } })] });
        renderPage("/practice?game=flags");
        await userEvent.click(await screen.findByRole("button", { name: "Start the game" }));
        await screen.findByAltText("The flag in question");
        await settle();
        await userEvent.keyboard("1");
        await screen.findByText("The wall holds");
        expect(api.sent()).toHaveLength(1);
        expect((animate.mock.contexts as unknown as Element[]).filter((el) => !el.classList.contains("ar-fuse-burnt"))).toEqual([]);
      } finally {
        Reflect.deleteProperty(Element.prototype, "animate");
      }
    });

    it("reacts once to a tap and to a click without a pointer", async () => {
      mockGame();
      renderPage();
      const input = await start();
      const key = screen.getByRole("button", { name: "4" });
      fireEvent.pointerDown(key, { button: 0 });
      fireEvent.click(key);
      expect(input).toHaveValue("4");
      fireEvent.click(key);
      expect(input).toHaveValue("44");
    });
  });
});

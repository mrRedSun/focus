import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { SelectedPersonContext } from "@/features/people/selected-person-context";
import type { AnswerResult, GameStatus, Round } from "./api";
import { answerResult, doneResult, round, starSteps, wrongResult } from "./fixtures";
import { PracticePage } from "./PracticePage";

const status = (over: Partial<GameStatus["eligibility"]> = {}, active: Round | null = null): GameStatus => ({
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
  mastery: [
    { fact: "7x8", level: "learning", attempts: 3, wrong: 2, avg_ms: 6000 },
    { fact: "3x3", level: "mastered", attempts: 4, wrong: 0, avg_ms: 1000 },
    { fact: "6x14", level: "good", attempts: 2, wrong: 0, avg_ms: 5000 },
    { fact: "13x19", level: "learning", attempts: 1, wrong: 1, avg_ms: 20_000 },
  ],
});

interface Call {
  method: string;
  path: string;
  body: unknown;
}

interface Api {
  status?: GameStatus;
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
      if (path.startsWith("/api/games/multiplication?")) return reply(st);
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

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <SelectedPersonContext.Provider value={{ personId: 7, setPersonId: vi.fn() }}>
        <MemoryRouter initialEntries={["/practice?group=1"]}>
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

describe("PracticePage", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  describe("start", () => {
    it("says what a game can earn and which score earns it", async () => {
      mockGame();
      renderPage();
      expect(await screen.findByText("Unblock Reddit for up to 5 minutes")).toBeInTheDocument();
      expect(screen.getByText(/1 of 5 rewarded games used today/)).toBeInTheDocument();
      const steps = within(screen.getByRole("list", { name: "What a score earns" })).getAllByRole("listitem");
      expect(steps.map((s) => s.textContent)).toEqual(["1 star:40%1 min", "2 stars:50%2 min", "3 stars:60%3 min", "4 stars:70%4 min", "5 stars:85%5 min"]);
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
      const grid = await screen.findByRole("table", { name: "Round 1: 3 to 12" });
      expect(within(grid).getAllByRole("cell")).toHaveLength(100);
      expect(within(grid).getByLabelText("7 × 8: Learning")).toHaveTextContent("56");
      expect(within(grid).getByLabelText("8 × 7: Learning")).toBeInTheDocument();
      expect(within(grid).getByLabelText("12 × 12: Not asked yet")).toBeInTheDocument();
      const second = within(screen.getByRole("table", { name: "Round 2: 3 to 9 times 13 to 19" }));
      expect(second.getByLabelText("6 × 14: Good")).toHaveTextContent("84");
      const third = within(screen.getByRole("table", { name: "Round 3: 13 to 19" }));
      expect(third.getByLabelText("19 × 13: Learning")).toHaveTextContent("247");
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
      expect(screen.getByText("1020 to star 1: +1 min")).toBeInTheDocument();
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

  describe("rounds", () => {
    it("stops between two rounds until the player goes on", async () => {
      const second = { ...round, seq: 11, prompt: "14 × 6", stage: 2, correct: 10, score: 830, limit_ms: 12_000 };
      const api = mockGame({ first: { ...round, seq: 10, stage_correct: 9, correct: 9, score: 750 }, answers: [answerResult({ round: second })] });
      renderPage();
      await start();
      await userEvent.keyboard("56{Enter}");
      const next = await screen.findByRole("button", { name: "Start round 2" });
      expect(next).toHaveFocus();
      expect(next).toHaveAccessibleDescription(/Round 1 cleared\. \+80 points\. Not one miss\..*concrete walls\. 13 to 19 times 3 to 9\. 12 seconds a wall\./);
      expect(api.calls.some((c) => c.path.endsWith("/questions/11/start"))).toBe(false);
      await userEvent.click(next);
      expect(await screen.findByLabelText("Answer to 14 × 6")).toHaveFocus();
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
    const last = { ...round, stage: 3, stage_correct: 9, seq: 32, correct: 29 };
    const finish = async (res: AnswerResult, first = last) => {
      mockGame({ first, answers: [res] });
      renderPage();
      await start();
      expect(screen.getByText("Last wall")).toBeInTheDocument();
      await userEvent.keyboard("56{Enter}");
      return (await screen.findByRole("heading", { level: 1 })).textContent;
    };

    it.each([
      [3, "Great escape. 1950 points, 3 of 5 stars. You earned 3 min. The block is lifted until", "150 points short of star 4."],
      [5, "Total demolition. 2700 points, 5 of 5 stars. You earned 5 min. The block is lifted until", null],
    ])("turns %i stars into minutes", async (stars, heading, missing) => {
      expect(await finish(doneResult(stars))).toContain(heading);
      if (missing) expect(screen.getByText(missing)).toBeInTheDocument();
      else expect(screen.queryByText(/points short/)).not.toBeInTheDocument();
      expect(screen.getByText("Longest combo")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Play again" })).toHaveFocus();
    });

    it("is kind about no stars and says what was missing", async () => {
      expect(await finish(doneResult(0))).toBe("The wall held. 900 points, 0 of 5 stars. No minutes this time, and no rewarded game used up.");
      expect(screen.getByText(/Only 300 points short of the first star/)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Play again" })).toBeInTheDocument();
    });

    it("celebrates a practice game and says that it earned nothing", async () => {
      const res = doneResult(3);
      const heading = await finish({ ...res, grant: null, no_reward: "not_blocked", round: { ...res.round, rewarded: false } }, { ...last, rewarded: false });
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

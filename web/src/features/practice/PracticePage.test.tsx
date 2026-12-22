import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router";
import { SelectedPersonContext } from "@/features/people/selected-person-context";
import type { AnswerResult, GameStatus, Round } from "./api";
import { PracticePage } from "./PracticePage";

const round: Round = {
  id: "0123456789abcdef0123456789abcdef",
  game: "multiplication",
  group_id: 1,
  status: "active",
  rewarded: true,
  seq: 1,
  prompt: "7 × 8",
  correct: 0,
  total: 10,
  answered: 0,
  wrong: 0,
  retry: 0,
  expires_at: "2026-12-21T20:15:00Z",
};

const status = (over: Partial<GameStatus["eligibility"]> = {}): GameStatus => ({
  eligibility: {
    rewardable: true,
    reason: "",
    group_name: "Reddit",
    reward_min: 3,
    rounds_today: 1,
    max_rounds: 5,
    blocked_until: "2026-12-22T03:00:00Z",
    ...over,
  },
  active: null,
  mastery: [
    { fact: "7x8", level: "learning", attempts: 3, wrong: 2, avg_ms: 6000 },
    { fact: "3x3", level: "mastered", attempts: 4, wrong: 0, avg_ms: 1000 },
  ],
});

type Reply = { status: number; body: unknown };

/** Answers fetch calls from a queue per "METHOD path"; records the calls. */
function mockSequence(routes: Record<string, Reply[]>) {
  const calls: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((path: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ method, path, body: typeof init?.body === "string" ? JSON.parse(init.body) : undefined });
      const queue = routes[`${method} ${path}`];
      const r = queue && queue.length > 1 ? queue.shift() : queue?.[0];
      if (!r) return Promise.resolve(new Response(JSON.stringify({ error: { code: "not_found", message: path } }), { status: 404 }));
      return Promise.resolve(new Response(JSON.stringify(r.body), { status: r.status }));
    }),
  );
  return calls;
}

const ok = (body: unknown): Reply => ({ status: 200, body });
const statusPath = "GET /api/games/multiplication?person=7&group=1";
const answerPath = `POST /api/games/rounds/${round.id}/answers`;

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

function result(over: Partial<AnswerResult>): AnswerResult {
  return { correct: true, prompt: "7 × 8", expected: 56, won: false, round: { ...round, seq: 2, correct: 1, answered: 1 }, grant: null, no_reward: "", ...over };
}

describe("PracticePage", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("says before starting that a win earns minutes", async () => {
    mockSequence({ [statusPath]: [ok(status())], "GET /api/me": [ok({ timezone: "UTC" })] });
    renderPage();
    expect(await screen.findByText("Win this round to unblock Reddit for 3 minutes")).toBeInTheDocument();
    expect(screen.getByText(/1 of 5 rewarded rounds used today/)).toBeInTheDocument();
  });

  it("says when a round is practice only", async () => {
    mockSequence({ [statusPath]: [ok(status({ rewardable: false, reason: "cap_reached" }))], "GET /api/me": [ok({ timezone: "UTC" })] });
    renderPage();
    expect(await screen.findByText("Practice only: this round earns no minutes")).toBeInTheDocument();
    expect(screen.getByText(/All 5 rewarded rounds for today are used/)).toBeInTheDocument();
  });

  it("plays with the keyboard, shows the right answer after a mistake, and wins", async () => {
    const calls = mockSequence({
      [statusPath]: [ok(status())],
      "GET /api/me": [ok({ timezone: "UTC" })],
      "POST /api/games/multiplication/rounds": [ok(round)],
      [answerPath]: [
        ok(result({ correct: false, round: { ...round, seq: 2, prompt: "4 × 9", answered: 1, wrong: 1 } })),
        ok(result({ won: true, round: { ...round, status: "won", seq: 12, correct: 10, answered: 11, wrong: 1 }, grant: { start: "2026-12-21T20:00:00Z", until: "2026-12-21T20:03:00Z" } })),
      ],
    });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: "Start a round" }));
    expect(await screen.findByLabelText("Answer to 7 × 8")).toHaveFocus();
    await userEvent.keyboard("55{Enter}");
    expect(await screen.findByText("7 × 8 = 56. It comes back later.")).toBeInTheDocument();
    expect(screen.getByLabelText("Answer to 4 × 9")).toBeInTheDocument();
    expect(calls.find((c) => c.method === "POST" && c.path.endsWith("/answers"))?.body).toEqual({ seq: 1, answer: "55" });

    // The keypad works too.
    const pad = screen.getByRole("group", { name: "Number pad" });
    await userEvent.click(within(pad).getByRole("button", { name: "3" }));
    await userEvent.click(within(pad).getByRole("button", { name: "7" }));
    await userEvent.click(within(pad).getByRole("button", { name: "Delete" }));
    await userEvent.click(within(pad).getByRole("button", { name: "6" }));
    await userEvent.click(within(pad).getByRole("button", { name: "OK" }));
    expect(await screen.findByText("Round won!")).toBeInTheDocument();
    expect(screen.getByText(/The block is lifted until/)).toBeInTheDocument();
    const answers = calls.filter((c) => c.path.endsWith("/answers"));
    expect(answers[1]?.body).toEqual({ seq: 2, answer: "36" });
  });

  it("counts the missed questions still waiting, not all mistakes", async () => {
    mockSequence({
      [statusPath]: [ok(status())],
      "GET /api/me": [ok({ timezone: "UTC" })],
      "POST /api/games/multiplication/rounds": [ok(round)],
      [answerPath]: [
        ok(result({ correct: false, round: { ...round, seq: 2, prompt: "4 × 9", answered: 1, wrong: 1, retry: 1 } })),
        ok(result({ round: { ...round, seq: 3, prompt: "7 × 8", answered: 2, correct: 1, wrong: 1, retry: 1 } })),
        ok(result({ round: { ...round, seq: 4, prompt: "5 × 5", answered: 3, correct: 2, wrong: 1, retry: 0 } })),
      ],
    });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: "Start a round" }));
    await userEvent.keyboard("1{Enter}");
    expect(await screen.findByText("1 to try again")).toBeInTheDocument();
    await userEvent.keyboard("36{Enter}");
    await screen.findByLabelText("Answer to 7 × 8");
    await userEvent.keyboard("56{Enter}");
    await screen.findByLabelText("Answer to 5 × 5");
    expect(screen.queryByText(/to try again/)).not.toBeInTheDocument();
  });

  it("hides the products in the grid while a round is played", async () => {
    mockSequence({ [statusPath]: [ok({ ...status(), active: round })], "GET /api/me": [ok({ timezone: "UTC" })] });
    renderPage();
    await screen.findByLabelText("Answer to 7 × 8");
    const grid = screen.getByRole("table", { name: "Mastery of the multiplication table" });
    for (const c of within(grid).getAllByRole("cell")) {
      expect(c).toHaveTextContent(/^$/);
      expect(c.getAttribute("title") ?? "").not.toMatch(/=/);
      expect(c.getAttribute("aria-label") ?? "").not.toMatch(/\d+ × \d+ = /);
    }
    expect(within(grid).getByLabelText("7 × 8: Learning")).toBeInTheDocument();
  });

  it("goes back to the start when the round moved on elsewhere", async () => {
    mockSequence({
      [statusPath]: [ok(status())],
      "GET /api/me": [ok({ timezone: "UTC" })],
      "POST /api/games/multiplication/rounds": [ok(round)],
      [answerPath]: [{ status: 409, body: { error: { code: "conflict", message: "the round expired: conflict" } } }],
    });
    renderPage();
    await userEvent.click(await screen.findByRole("button", { name: "Start a round" }));
    await userEvent.keyboard("56{Enter}");
    expect(await screen.findByText("the round expired: conflict")).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Start a round" })).toBeInTheDocument();
    });
  });

  it("resumes a round in progress instead of starting another", async () => {
    mockSequence({ [statusPath]: [ok({ ...status(), active: { ...round, prompt: "6 × 6", seq: 4, correct: 3 } })], "GET /api/me": [ok({ timezone: "UTC" })] });
    renderPage();
    expect(await screen.findByLabelText("Answer to 6 × 6")).toBeInTheDocument();
    expect(screen.getByText("3 of 10 right")).toBeInTheDocument();
  });

  it("shows the mastery grid with commuted facts in one record", async () => {
    mockSequence({ [statusPath]: [ok(status())], "GET /api/me": [ok({ timezone: "UTC" })] });
    renderPage();
    const grid = await screen.findByRole("table", { name: "Mastery of the multiplication table" });
    expect(within(grid).getAllByRole("cell")).toHaveLength(100);
    // Between rounds the products are shown.
    expect(within(grid).getByLabelText("7 × 8: Learning")).toHaveTextContent("56");
    expect(within(grid).getByLabelText("7 × 8: Learning")).toBeInTheDocument();
    expect(within(grid).getByLabelText("8 × 7: Learning")).toBeInTheDocument();
    expect(within(grid).getByLabelText("3 × 3: Mastered")).toBeInTheDocument();
    expect(within(grid).getByLabelText("12 × 12: Not asked yet")).toBeInTheDocument();
  });
});

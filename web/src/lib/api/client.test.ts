import { ApiError, http, withQuery } from "./client";

describe("api client", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("builds query strings and skips undefined values", () => {
    expect(withQuery("/api/history", { person: 1, from: "2026-12-01", to: undefined })).toBe(
      "/api/history?person=1&from=2026-12-01",
    );
    expect(withQuery("/api/people", {})).toBe("/api/people");
  });

  it("sends JSON and parses the response", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ id: 1, name: "Alex" }), { status: 201 }));
    vi.stubGlobal("fetch", fetchMock);
    await expect(http.post("/api/people", { name: "Alex" })).resolves.toEqual({ id: 1, name: "Alex" });
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(path).toBe("/api/people");
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"name":"Alex"}');
    expect(init.headers).toMatchObject({ "Content-Type": "application/json" });
  });

  it("turns error bodies into ApiError with field details", async () => {
    const body = { error: { code: "invalid", message: "invalid input", fields: { name: "required" } } };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status: 400 })));
    const err = await http.get("/api/people").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 400, code: "invalid", fields: { name: "required" } });
  });

  it("handles errors without a JSON body", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("", { status: 502 })));
    await expect(http.get("/api/people")).rejects.toMatchObject({ status: 502, code: "unknown" });
  });
});

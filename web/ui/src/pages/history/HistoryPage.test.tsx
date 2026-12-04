import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import HistoryPage, { describePlay } from "./HistoryPage";
import type { MediaServer, Play } from "@/api/plays";

const connected: MediaServer = {
  configured: true,
  kind: "plex",
  name: "nas",
  url: "http://plex:32400",
  token_set: true,
  last_read_at: "2026-12-01T10:00:00Z",
  last_read_ok: true,
};

const movie: Play = {
  id: "p1",
  title_id: "t1",
  watched_at: "2026-11-30T20:00:00Z",
  person_id: "sam",
  person_name: "Sam",
  kind: "movie",
  title: "Heat",
  year: 1995,
  matched: true,
  player_name: "Living Room TV",
  player_platform: "Android",
};

const episode: Play = {
  id: "p2",
  title_id: "t2",
  show_key: "300",
  watched_at: "2026-11-29T20:00:00Z",
  person_id: "dana",
  person_name: "Dana",
  kind: "episode",
  title: "Work Drinks",
  show_title: "Slow Horses",
  season: 1,
  episode: 2,
  matched: true,
};

interface Fake {
  server?: MediaServer;
  plays?: Play[];
  total?: number;
  playsStatus?: number;
}

/** Stubs fetch and returns the list of /plays URLs requested. */
function renderPage(fake: Fake = {}) {
  const requested: string[] = [];
  const plays = fake.plays ?? [movie, episode];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
      if (url.startsWith("/api/v1/server")) return json(fake.server ?? connected);
      if (url.startsWith("/api/v1/people")) {
        return json({
          people: [
            { id: "dana", name: "Dana", plays: 1 },
            { id: "sam", name: "Sam", plays: 1 },
          ],
        });
      }
      if (url.startsWith("/api/v1/plays")) {
        requested.push(url);
        if (fake.playsStatus) return json({ title: "Database is locked" }, fake.playsStatus);
        return json({ plays, total: fake.total ?? plays.length, page: 1, per_page: 50 });
      }
      return json({ title: "Not Found" }, 404);
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <HistoryPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return requested;
}

afterEach(() => vi.unstubAllGlobals());

describe("describePlay", () => {
  it("leads with the show for an episode and the title for a movie", () => {
    expect(describePlay(episode)).toEqual({ main: "Slow Horses", detail: "S01E02 · Work Drinks" });
    expect(describePlay(movie)).toEqual({ main: "Heat", detail: "1995" });
  });

  it("copes with what is missing", () => {
    expect(describePlay({ ...movie, year: undefined })).toEqual({ main: "Heat", detail: "" });
    expect(describePlay({ ...episode, show_title: "" })).toEqual({ main: "Work Drinks", detail: "S01E02" });
  });
});

describe("HistoryPage", () => {
  it("lists who watched what on what", async () => {
    renderPage();
    expect(await screen.findByText("Heat")).toBeInTheDocument();
    expect(screen.getByText("Sam")).toBeInTheDocument();
    expect(screen.getByText("Living Room TV")).toBeInTheDocument();
    expect(screen.getByText("Slow Horses")).toBeInTheDocument();
    expect(screen.getByText("S01E02 · Work Drinks")).toBeInTheDocument();
    expect(screen.getByText("2 plays")).toBeInTheDocument();
  });

  it("points to setup when no media server is connected", async () => {
    renderPage({ server: { ...connected, configured: false, token_set: false }, plays: [] });
    expect(await screen.findByRole("link", { name: "Connect your Plex server" })).toHaveAttribute(
      "href",
      "/settings/server",
    );
    expect(await screen.findByText("No plays on record yet.")).toBeInTheDocument();
  });

  it("warns when the last read failed, so missing plays are not taken for nothing watched", async () => {
    renderPage({ server: { ...connected, last_read_ok: false, last_error: "plex: answered 500" } });
    expect(await screen.findByRole("alert")).toHaveTextContent("recent plays may be missing");
  });

  it("says so when a play's item is gone from the server", async () => {
    renderPage({ plays: [{ ...movie, matched: false, year: undefined }] });
    expect(await screen.findByText("no longer on the server")).toBeInTheDocument();
  });

  it("asks the server for the chosen person, kind and search", async () => {
    const requested = renderPage();
    await screen.findByText("Heat");

    await userEvent.selectOptions(screen.getByLabelText("Person"), "sam");
    await waitFor(() => expect(requested.at(-1)).toContain("person_id=sam"));

    await userEvent.selectOptions(screen.getByLabelText("Kind"), "episode");
    await waitFor(() => expect(requested.at(-1)).toContain("kind=episode"));

    await userEvent.type(screen.getByLabelText("Search titles"), "slow");
    await waitFor(() => expect(requested.at(-1)).toContain("q=slow"));
  });

  it("pages through more plays than fit, and a new filter returns to the first page", async () => {
    const requested = renderPage({ total: 120 });
    await screen.findByText("Heat");
    expect(screen.getByText("Page 1 of 3")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Newer" })).toBeDisabled();

    await userEvent.click(screen.getByRole("button", { name: "Older" }));
    await waitFor(() => expect(requested.at(-1)).toContain("page=2"));

    await userEvent.selectOptions(screen.getByLabelText("Kind"), "movie");
    await waitFor(() => expect(requested.at(-1)).toContain("page=1"));
  });

  it("says a filter matched nothing, rather than that nothing was watched", async () => {
    renderPage({ plays: [] });
    await screen.findByText("No plays on record yet.");
    await userEvent.type(screen.getByLabelText("Search titles"), "zzz");
    expect(await screen.findByText("No plays match.")).toBeInTheDocument();
  });

  it("shows an error when the history cannot be loaded", async () => {
    renderPage({ playsStatus: 500 });
    expect(await screen.findByRole("alert")).toHaveTextContent("Could not load the history");
  });
});

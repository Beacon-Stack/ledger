import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import StatsView from "./StatsView";
import NowPlaying, { clock } from "./NowPlaying";
import { bySeason } from "@/pages/title/TitlePage";
import type { Playing, Stats } from "@/api/stats";

const none = { plays: 0, minutes: 0 };
const split = { movies: none, episodes: none };

const stats: Stats = {
  from: "2026-11-30",
  total: { plays: 3, minutes: 216 },
  movies: { plays: 1, minutes: 120 },
  episodes: { plays: 2, minutes: 96 },
  titles: 2,
  bucket_unit: "day",
  buckets: [
    {
      start: "2026-11-30",
      movies: { plays: 1, minutes: 120 },
      episodes: { plays: 1, minutes: 48 },
    },
    { start: "2026-12-01", movies: none, episodes: { plays: 1, minutes: 48 } },
  ],
  weekdays: Array.from({ length: 7 }, () => split),
  hours: Array.from({ length: 24 }, () => split),
  top_movies: [
    {
      key: "t1",
      kind: "movie",
      title: "Heat",
      year: 1995,
      amount: { plays: 1, minutes: 120 },
      people: ["Sam"],
    },
  ],
  top_shows: [
    {
      key: "300",
      kind: "show",
      title: "Slow Horses",
      amount: { plays: 2, minutes: 96 },
      people: ["Dana"],
    },
  ],
  people: [
    {
      id: "dana",
      name: "Dana",
      amount: { plays: 2, minutes: 96 },
      movies: 0,
      episodes: 2,
    },
    {
      id: "sam",
      name: "Sam",
      amount: { plays: 1, minutes: 120 },
      movies: 1,
      episodes: 0,
    },
  ],
  players: [
    { name: "Phone", platform: "iOS", amount: { plays: 2, minutes: 96 } },
  ],
  recent: [
    {
      key: "300",
      kind: "show",
      title: "Slow Horses",
      amount: none,
      people: ["Dana"],
    },
    { kind: "show", title: "Gone Show", amount: none, people: ["Dana"] },
  ],
};

const playing: Playing = {
  key: "12",
  kind: "episode",
  title: "Work Drinks",
  show_title: "Slow Horses",
  season: 1,
  episode: 2,
  person_name: "Dana",
  player_name: "Phone",
  state: "paused",
  position_ms: 728000,
  duration_ms: 2912000,
  transcoding: true,
  resolution: "1080",
};

const slicePlays = [
  {
    id: "p1",
    watched_at: "2026-11-30T20:00:00Z",
    person_id: "sam",
    person_name: "Sam",
    kind: "movie",
    title: "Heat",
    year: 1995,
    title_id: "t1",
  },
  {
    id: "p2",
    watched_at: "2026-11-30T16:00:00Z",
    person_id: "dana",
    person_name: "Dana",
    kind: "episode",
    title: "Failure's Contagious",
    show_title: "Slow Horses",
    season: 1,
    episode: 1,
    title_id: "t2",
    show_key: "300",
  },
];

function renderWith(
  ui: React.ReactNode,
  now: Playing[] = [],
  data: Stats = stats,
) {
  const requested: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      requested.push(url);
      if (url.startsWith("/api/v1/stats/plays")) {
        return new Response(JSON.stringify({ plays: slicePlays }));
      }
      if (url.startsWith("/api/v1/stats"))
        return new Response(JSON.stringify(data));
      if (url.startsWith("/api/v1/people")) {
        return new Response(
          JSON.stringify({
            people: [
              { id: "dana", name: "Dana", plays: 2 },
              { id: "sam", name: "Sam", plays: 1 },
            ],
          }),
        );
      }
      if (url.startsWith("/api/v1/now"))
        return new Response(JSON.stringify({ playing: now }));
      return new Response("{}", { status: 404 });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  );
  return requested;
}

afterEach(() => vi.unstubAllGlobals());

describe("StatsView", () => {
  it("shows the totals, what was watched most and who watched", async () => {
    renderWith(<StatsView />);
    expect(
      await screen.findByText("Plays in the last 90 days"),
    ).toBeInTheDocument();
    expect(screen.getByText("3.6 h")).toBeInTheDocument();

    const shows = screen
      .getByRole("heading", { name: "Most watched shows" })
      .closest("section")!;
    expect(
      within(shows).getByRole("link", { name: /Slow Horses/ }),
    ).toHaveAttribute("href", "/shows/300");
    expect(within(shows).getByText("2 plays")).toBeInTheDocument();
    const movies = screen
      .getByRole("heading", { name: "Most watched movies" })
      .closest("section")!;
    expect(within(movies).getByRole("link", { name: /Heat/ })).toHaveAttribute(
      "href",
      "/movies/t1",
    );

    const who = screen
      .getByRole("heading", { name: "Who watched" })
      .closest("section")!;
    expect(within(who).getByRole("link", { name: /Dana/ })).toHaveAttribute(
      "href",
      "/people/dana",
    );
  });

  it("does not link a show that can no longer be opened", async () => {
    renderWith(<StatsView />);
    // Its name is under the poster, and on the card standing in for one.
    const names = await screen.findAllByText("Gone Show");
    expect(names.length).toBeGreaterThan(0);
    for (const el of names) expect(el.closest("a")).toBeNull();
  });

  it("asks again for the chosen period, and counts by time when asked", async () => {
    const requested = renderWith(<StatsView />);
    await screen.findByText("Plays in the last 90 days");
    expect(requested.some((u) => u.includes("days=90"))).toBe(true);

    await userEvent.click(screen.getByRole("button", { name: "All time" }));
    expect(await screen.findByText("Plays on record")).toBeInTheDocument();
    expect(requested.some((u) => u.includes("days=0"))).toBe(true);

    await userEvent.click(screen.getByRole("button", { name: "Time" }));
    const shows = screen
      .getByRole("heading", { name: "Most watched shows" })
      .closest("section")!;
    expect(within(shows).getByText("1.6 h")).toBeInTheDocument();
  });

  it("narrows the whole page to the person chosen, and back to everyone", async () => {
    const requested = renderWith(<StatsView />);
    await screen.findByText("Plays in the last 90 days");
    expect(
      requested
        .filter((u) => u.includes("/stats"))
        .every((u) => !u.includes("person_id")),
    ).toBe(true);

    await userEvent.selectOptions(
      await screen.findByLabelText("Person"),
      "sam",
    );
    await vi.waitFor(() =>
      expect(
        requested.some(
          (u) => u.includes("person_id=sam") && u.includes("days=90"),
        ),
      ).toBe(true),
    );
    await vi.waitFor(() =>
      expect(
        screen.queryByRole("heading", { name: "Who watched" }),
      ).not.toBeInTheDocument(),
    );

    await userEvent.selectOptions(screen.getByLabelText("Person"), "");
    expect(
      await screen.findByRole("heading", { name: "Who watched" }),
    ).toBeInTheDocument();
  });

  it("lists what was played in a column when it is chosen, and closes again", async () => {
    const requested = renderWith(<StatsView />);
    await screen.findByText("Plays in the last 90 days");

    const plot = screen.getByRole("group", { name: "Plays per day" });
    plot.focus();
    await userEvent.keyboard("{ArrowRight}{Enter}");

    const panel = await screen.findByRole("region", { name: /^Played / });
    await vi.waitFor(() => expect(within(panel).getByRole("heading")).toHaveTextContent("2 plays"));
    expect(within(panel).getByRole("link", { name: /Heat/ })).toHaveAttribute(
      "href",
      "/movies/t1",
    );
    expect(
      within(panel).getByRole("link", { name: /Slow Horses/ }),
    ).toHaveAttribute("href", "/shows/300");
    expect(
      within(panel).getByText("S01E01 · Failure's Contagious"),
    ).toBeInTheDocument();
    expect(
      requested.some(
        (u) =>
          u.includes("/stats/plays") &&
          u.includes("days=90") &&
          u.includes("bucket=2026-11-30"),
      ),
    ).toBe(true);

    // The same column again closes it; so does changing the period.
    await userEvent.keyboard("{Enter}");
    expect(
      screen.queryByRole("region", { name: /^Played / }),
    ).not.toBeInTheDocument();
    await userEvent.keyboard("{Enter}");
    await screen.findByRole("region", { name: /^Played / });
    await userEvent.click(screen.getByRole("button", { name: "All time" }));
    await vi.waitFor(() =>
      expect(
        screen.queryByRole("region", { name: /^Played / }),
      ).not.toBeInTheDocument(),
    );
  });

  it("offers no choice of person on a page that is about one", async () => {
    renderWith(<StatsView personId="sam" />);
    await screen.findByText("Plays in the last 90 days");
    expect(screen.queryByLabelText("Person")).not.toBeInTheDocument();
  });

  it("asks for one person's plays and leaves out the list of people", async () => {
    const requested = renderWith(<StatsView personId="sam" />);
    await screen.findByText("Plays in the last 90 days");
    expect(requested.some((u) => u.includes("person_id=sam"))).toBe(true);
    expect(
      screen.queryByRole("heading", { name: "Who watched" }),
    ).not.toBeInTheDocument();
  });

  it("says nothing was watched, not zeros in charts", async () => {
    renderWith(<StatsView />, [], {
      ...stats,
      total: none,
      top_movies: [],
      top_shows: [],
      people: [],
      players: [],
      recent: [],
    });
    expect(
      await screen.findByText("Nothing was watched in the last 90 days."),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Day by day" }),
    ).not.toBeInTheDocument();
  });
});

describe("NowPlaying", () => {
  it("takes no room when nothing is playing", async () => {
    const requested = renderWith(<NowPlaying />);
    await vi.waitFor(() => expect(requested.length).toBeGreaterThan(0));
    expect(screen.queryByText("Now playing")).not.toBeInTheDocument();
  });

  it("says who is watching what, how far in, and how it is being sent", async () => {
    renderWith(<NowPlaying />, [playing]);
    expect(await screen.findByText("Now playing")).toBeInTheDocument();
    expect(screen.getByText("Slow Horses")).toBeInTheDocument();
    expect(screen.getByText("S01E02 · Work Drinks")).toBeInTheDocument();
    expect(screen.getByText("Dana")).toBeInTheDocument();
    expect(screen.getByText("has it paused")).toBeInTheDocument();
    expect(screen.getByText("Phone · 1080p · Transcoding")).toBeInTheDocument();
    expect(screen.getByRole("progressbar")).toHaveAttribute(
      "aria-valuenow",
      "25",
    );
    expect(screen.getByText("12:08")).toBeInTheDocument();
  });

  it("writes positions as a clock", () => {
    expect(clock(0)).toBe("0:00");
    expect(clock(728000)).toBe("12:08");
    expect(clock(3728000)).toBe("1:02:08");
  });
});

describe("bySeason", () => {
  it("groups a show's watched episodes under their seasons", () => {
    const e = (season: number, episode: number) => ({
      season,
      episode,
      title: "",
      plays: 1,
      people: [],
    });
    expect(
      bySeason([e(1, 1), e(1, 4), e(2, 1)]).map((s) => [
        s.season,
        s.episodes.length,
      ]),
    ).toEqual([
      [1, 2],
      [2, 1],
    ]);
  });
});

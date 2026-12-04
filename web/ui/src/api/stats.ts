import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiFetch } from "./client";

/** Completed plays and their running time added up. Mirrors amountBody. */
export interface Amount {
  plays: number;
  minutes: number;
}

export interface Split {
  movies: Amount;
  episodes: Amount;
}

export interface Bucket extends Split {
  /** The day, or the Monday of the week, as YYYY-MM-DD. */
  start: string;
}

export interface TopTitle {
  /** A movie's id or a show's key; absent when it cannot be opened. */
  key?: string;
  kind: "movie" | "show";
  title: string;
  year?: number;
  poster?: string;
  art?: string;
  amount: Amount;
  people: string[];
  last_seen?: string;
}

export interface TopPerson {
  id: string;
  name: string;
  amount: Amount;
  movies: number;
  episodes: number;
  last_seen?: string;
}

export interface TopPlayer {
  name: string;
  platform?: string;
  amount: Amount;
}

/** GET /api/v1/stats. Mirrors statsOutput in internal/api/v1/stats.go. */
export interface Stats {
  from: string;
  total: Amount;
  movies: Amount;
  episodes: Amount;
  titles: number;
  bucket_unit: "day" | "week";
  buckets: Bucket[];
  weekdays: Split[];
  hours: Split[];
  top_movies: TopTitle[];
  top_shows: TopTitle[];
  people: TopPerson[];
  players: TopPlayer[];
  recent: TopTitle[];
}

export interface Playing {
  key: string;
  kind: "movie" | "episode";
  title: string;
  year?: number;
  show_title?: string;
  season?: number;
  episode?: number;
  person_name: string;
  player_name?: string;
  platform?: string;
  state: string;
  position_ms: number;
  duration_ms: number;
  transcoding: boolean;
  resolution?: string;
  poster?: string;
  art?: string;
}

export interface Viewing {
  watched_at: string;
  person_id: string;
  person_name: string;
  player_name?: string;
  season?: number;
  episode?: number;
  episode_title?: string;
}

export interface EpisodeWatch {
  season: number;
  episode: number;
  title: string;
  plays: number;
  people: string[];
  last_seen?: string;
}

/** GET /api/v1/movies/{id} and /shows/{key}. Mirrors detailBody. */
export interface Detail {
  kind: "movie" | "show";
  title: string;
  year?: number;
  poster?: string;
  art?: string;
  tmdb_id?: number;
  amount: Amount;
  people: TopPerson[];
  viewings: Viewing[];
  episodes: EpisodeWatch[];
}

/** Where the browser gets one of the media server's pictures. */
export function imageUrl(path: string | undefined, size: "poster" | "art"): string | undefined {
  if (!path) return undefined;
  return `/api/v1/image?size=${size}&path=${encodeURIComponent(path)}`;
}

/** The viewer's time zone, so "Friday evening" means theirs. */
function timeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

export function useStats(days: number, personId = "") {
  const params = new URLSearchParams({ days: String(days), tz: timeZone() });
  if (personId) params.set("person_id", personId);
  return useQuery({
    queryKey: ["stats", days, personId],
    queryFn: () => apiFetch<Stats>(`/stats?${params.toString()}`),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
  });
}

/** One play behind a chart column. Mirrors slicePlayBody. */
export interface SlicePlay {
  id: string;
  watched_at: string;
  person_id: string;
  person_name: string;
  kind: "movie" | "episode";
  title: string;
  year?: number;
  show_title?: string;
  season?: number;
  episode?: number;
  title_id: string;
  show_key?: string;
  poster?: string;
  player_name?: string;
}

/** Which column of which chart: "bucket=2026-11-30", "weekday=0", "hour=21". */
export type SliceParam = `bucket=${string}` | `weekday=${number}` | `hour=${number}`;

/** The plays one chart column counted, for the same period and person. */
export function useSlice(days: number, personId: string, slice: SliceParam | null) {
  const params = new URLSearchParams({ days: String(days), tz: timeZone() });
  if (personId) params.set("person_id", personId);
  return useQuery({
    queryKey: ["stats-plays", days, personId, slice],
    queryFn: () => apiFetch<{ plays: SlicePlay[] }>(`/stats/plays?${params.toString()}&${slice ?? ""}`),
    enabled: slice !== null,
  });
}

export function useNow() {
  return useQuery({
    queryKey: ["now"],
    queryFn: () => apiFetch<{ playing: Playing[]; error?: string }>("/now"),
    refetchInterval: 10_000,
  });
}

export function useDetail(kind: "movie" | "show", key: string) {
  return useQuery({
    queryKey: ["detail", kind, key],
    queryFn: () => apiFetch<Detail>(`/${kind === "movie" ? "movies" : "shows"}/${encodeURIComponent(key)}`),
    enabled: key !== "",
  });
}

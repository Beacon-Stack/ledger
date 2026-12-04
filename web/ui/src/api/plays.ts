import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "./client";

/** GET /api/v1/server. Mirrors serverBody in internal/api/v1/plays.go. */
export interface MediaServer {
  configured: boolean;
  kind: string;
  name: string;
  url: string;
  token_set: boolean;
  last_read_at?: string;
  last_read_ok: boolean;
  last_error?: string;
  last_full_read_at?: string;
}

/** One completed play. Mirrors playBody. */
export interface Play {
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
  tmdb_id?: number;
  show_tmdb_id?: number;
  matched: boolean;
  player_name?: string;
  player_platform?: string;
  /** For /movies/{id} when the play is of a movie. */
  title_id: string;
  /** For /shows/{key}; episodes only. */
  show_key?: string;
  /** Picture path: the movie's poster, or the show's. */
  poster?: string;
}

export interface PlayList {
  plays: Play[];
  total: number;
  page: number;
  per_page: number;
}

export interface Person {
  id: string;
  name: string;
  plays: number;
  last_watched_at?: string;
}

export interface PlayFilter {
  personId: string;
  kind: "" | "movie" | "episode";
  search: string;
  page: number;
}

export const PLAYS_PER_PAGE = 50;

// How often pages showing plays ask again. The server reads the media
// server's history every five minutes.
const REFRESH_MS = 60_000;

export function useServer() {
  return useQuery({
    queryKey: ["server"],
    queryFn: () => apiFetch<MediaServer>("/server"),
    refetchInterval: REFRESH_MS,
  });
}

export function useSaveServer() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { url: string; token: string }) =>
      apiFetch<MediaServer>("/server", { method: "PUT", body: JSON.stringify(body) }),
    onSuccess: (server) => {
      qc.setQueryData(["server"], server);
      void qc.invalidateQueries({ queryKey: ["plays"] });
      void qc.invalidateQueries({ queryKey: ["people"] });
    },
  });
}

export function useReadHistory() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => apiFetch<{ message: string }>("/server/read", { method: "POST" }),
    onSuccess: () => {
      // The read runs in the background; look again once it has had time.
      setTimeout(() => {
        void qc.invalidateQueries({ queryKey: ["server"] });
        void qc.invalidateQueries({ queryKey: ["plays"] });
        void qc.invalidateQueries({ queryKey: ["people"] });
      }, 3000);
    },
  });
}

export function usePlays(filter: PlayFilter) {
  const params = new URLSearchParams({ page: String(filter.page), per_page: String(PLAYS_PER_PAGE) });
  if (filter.personId) params.set("person_id", filter.personId);
  if (filter.kind) params.set("kind", filter.kind);
  if (filter.search.trim()) params.set("q", filter.search.trim());
  return useQuery({
    queryKey: ["plays", filter],
    queryFn: () => apiFetch<PlayList>(`/plays?${params.toString()}`),
    placeholderData: keepPreviousData,
    refetchInterval: REFRESH_MS,
  });
}

export function usePeople() {
  return useQuery({
    queryKey: ["people"],
    queryFn: () => apiFetch<{ people: Person[] }>("/people"),
    refetchInterval: REFRESH_MS,
  });
}

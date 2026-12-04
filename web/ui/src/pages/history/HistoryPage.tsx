import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import PageHeader from "@beacon-shared/PageHeader";
import TableScroll from "@beacon-shared/TableScroll";
import { card } from "@/lib/styles";
import { formatDate, timeAgo } from "@/lib/utils";
import Poster from "@/components/Poster";
import { PLAYS_PER_PAGE, usePeople, usePlays, useServer, type Play, type PlayFilter } from "@/api/plays";

const control: React.CSSProperties = {
  height: 32,
  padding: "0 10px",
  fontSize: 13,
  borderRadius: 6,
  border: "1px solid var(--color-border-default)",
  background: "var(--color-bg-elevated)",
  color: "var(--color-text-primary)",
};

const th: React.CSSProperties = {
  textAlign: "left",
  padding: "8px 12px",
  fontSize: 11,
  fontWeight: 600,
  letterSpacing: "0.06em",
  textTransform: "uppercase",
  color: "var(--color-text-muted)",
  borderBottom: "1px solid var(--color-border-subtle)",
  whiteSpace: "nowrap",
};

const td: React.CSSProperties = {
  padding: "10px 12px",
  fontSize: 13,
  color: "var(--color-text-primary)",
  borderBottom: "1px solid var(--color-border-subtle)",
  verticalAlign: "middle",
};

const muted = { color: "var(--color-text-muted)" } as const;

function pad(n: number | undefined): string {
  return String(n ?? 0).padStart(2, "0");
}

/** "Slow Horses" + "S01E02 · Work Drinks", or "Heat" + "1995". */
export function describePlay(p: Play): { main: string; detail: string } {
  if (p.kind === "episode") {
    return {
      main: p.show_title || p.title,
      detail: `S${pad(p.season)}E${pad(p.episode)}${p.show_title && p.title ? ` · ${p.title}` : ""}`,
    };
  }
  return { main: p.title, detail: p.year ? String(p.year) : "" };
}

/** Where a play's movie or show has its own page, when it has one. */
function titlePath(p: Play): string | undefined {
  if (p.kind === "movie") return `/movies/${p.title_id}`;
  return p.show_key ? `/shows/${p.show_key}` : undefined;
}

function PlayRow({ play }: { play: Play }) {
  const what = describePlay(play);
  const to = titlePath(play);
  return (
    <tr>
      <td style={{ ...td, whiteSpace: "nowrap" }}>
        <div>{formatDate(play.watched_at, true)}</div>
        <div style={{ ...muted, fontSize: 12 }}>{timeAgo(play.watched_at)}</div>
      </td>
      <td style={{ ...td, whiteSpace: "nowrap" }}>
        <Link to={`/people/${play.person_id}`} className="tk-link">
          <span className="tk-link-title">{play.person_name}</span>
        </Link>
      </td>
      <td style={td}>
        <div style={{ display: "flex", gap: 12, alignItems: "center" }}>
          <Poster path={play.poster} title={what.main} width={30} radius={3} />
          <div style={{ minWidth: 0 }}>
            {to ? (
              <Link to={to} className="tk-link">
                <span className="tk-link-title">{what.main}</span>
              </Link>
            ) : (
              <div>{what.main}</div>
            )}
            <div style={{ ...muted, fontSize: 12 }}>
              {what.detail}
              {!play.matched && (
                <span title="This was already deleted from the media server when Tracker first saw the play.">
                  {what.detail ? " · " : ""}no longer on the server
                </span>
              )}
            </div>
          </div>
        </div>
      </td>
      <td style={{ ...td, whiteSpace: "nowrap" }}>{play.kind === "episode" ? "Episode" : "Movie"}</td>
      <td style={td}>
        <div>{play.player_name || <span style={muted}>Unknown</span>}</div>
        {play.player_platform && play.player_platform !== play.player_name && (
          <div style={{ ...muted, fontSize: 12 }}>{play.player_platform}</div>
        )}
      </td>
    </tr>
  );
}

export default function HistoryPage() {
  // A person's page links here with ?person= to start on their plays.
  const [params] = useSearchParams();
  const [filter, setFilter] = useState<PlayFilter>({ personId: params.get("person") ?? "", kind: "", search: "", page: 1 });
  const server = useServer();
  const people = usePeople();
  const plays = usePlays(filter);

  // Any change of filter starts again from the first page.
  const change = (patch: Partial<PlayFilter>) => setFilter((f) => ({ ...f, page: 1, ...patch }));

  const total = plays.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PLAYS_PER_PAGE));
  const filtered = filter.personId !== "" || filter.kind !== "" || filter.search.trim() !== "";

  return (
    <div style={{ padding: 24, maxWidth: 1100 }}>
      <PageHeader title="History" description="What was watched, by whom, and on what." />

      {server.data && !server.data.configured && (
        <div style={{ ...card, fontSize: 13, marginBottom: 16 }}>
          No media server is set up yet, so there is nothing to show.{" "}
          <Link to="/settings/server" style={{ color: "var(--color-accent)" }}>
            Connect your Plex server
          </Link>
          .
        </div>
      )}
      {server.data?.configured && server.data.last_read_at && !server.data.last_read_ok && (
        <div role="alert" style={{ ...card, fontSize: 13, marginBottom: 16, color: "var(--color-danger)" }}>
          The last read of the media server's history failed, so recent plays may be missing.{" "}
          <Link to="/settings/server" style={{ color: "inherit", textDecoration: "underline" }}>
            See what went wrong
          </Link>
          .
        </div>
      )}

      <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginBottom: 12 }}>
        <select
          aria-label="Person"
          style={control}
          value={filter.personId}
          onChange={(e) => change({ personId: e.target.value })}
        >
          <option value="">Everyone</option>
          {people.data?.people.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name} ({p.plays})
            </option>
          ))}
        </select>
        <select
          aria-label="Kind"
          style={control}
          value={filter.kind}
          onChange={(e) => change({ kind: e.target.value as PlayFilter["kind"] })}
        >
          <option value="">Movies and episodes</option>
          <option value="movie">Movies</option>
          <option value="episode">Episodes</option>
        </select>
        <input
          type="search"
          aria-label="Search titles"
          placeholder="Search titles"
          style={{ ...control, flex: "1 1 200px", maxWidth: 320 }}
          value={filter.search}
          onChange={(e) => change({ search: e.target.value })}
        />
      </div>

      {plays.error && (
        <div role="alert" style={{ ...card, color: "var(--color-danger)", fontSize: 13 }}>
          Could not load the history: {plays.error.message}
        </div>
      )}
      {plays.isLoading && <p style={{ fontSize: 13, color: "var(--color-text-secondary)" }}>Loading…</p>}

      {plays.data && plays.data.plays.length === 0 && (
        <p style={{ fontSize: 13, color: "var(--color-text-secondary)" }}>
          {filtered ? "No plays match." : "No plays on record yet."}
        </p>
      )}

      {plays.data && plays.data.plays.length > 0 && (
        <div style={{ ...card, padding: 0, overflow: "hidden" }}>
          <TableScroll minWidth={720}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={th}>When</th>
                  <th style={th}>Who</th>
                  <th style={th}>What</th>
                  <th style={th}>Kind</th>
                  <th style={th}>Played on</th>
                </tr>
              </thead>
              <tbody>
                {plays.data.plays.map((p) => (
                  <PlayRow key={p.id} play={p} />
                ))}
              </tbody>
            </table>
          </TableScroll>
        </div>
      )}

      {total > 0 && (
        <div
          style={{
            display: "flex",
            flexWrap: "wrap",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 8,
            marginTop: 12,
            fontSize: 13,
            color: "var(--color-text-secondary)",
          }}
        >
          <span>
            {total} {total === 1 ? "play" : "plays"}
          </span>
          {pages > 1 && (
            <span style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
              <button
                type="button"
                style={{ ...control, cursor: filter.page <= 1 ? "default" : "pointer", opacity: filter.page <= 1 ? 0.5 : 1 }}
                disabled={filter.page <= 1}
                onClick={() => setFilter((f) => ({ ...f, page: f.page - 1 }))}
              >
                Newer
              </button>
              <span>
                Page {filter.page} of {pages}
              </span>
              <button
                type="button"
                style={{
                  ...control,
                  cursor: filter.page >= pages ? "default" : "pointer",
                  opacity: filter.page >= pages ? 0.5 : 1,
                }}
                disabled={filter.page >= pages}
                onClick={() => setFilter((f) => ({ ...f, page: f.page + 1 }))}
              >
                Older
              </button>
            </span>
          )}
        </div>
      )}
    </div>
  );
}

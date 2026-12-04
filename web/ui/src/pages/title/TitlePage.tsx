import { Link, useParams } from "react-router-dom";
import { ArrowLeft, ExternalLink } from "lucide-react";
import TableScroll from "@beacon-shared/TableScroll";
import { card, sectionHeader } from "@/lib/styles";
import { formatDate, timeAgo } from "@/lib/utils";
import { formatMinutes, formatPlays, listNames, pad2 } from "@/lib/format";
import { imageUrl, useDetail, type Detail, type EpisodeWatch } from "@/api/stats";
import Poster from "@/components/Poster";
import { Avatar } from "@/components/StatsView";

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
  padding: "9px 12px",
  fontSize: 13,
  borderBottom: "1px solid var(--color-border-subtle)",
};

/** Groups a show's watched episodes by season, in order. */
export function bySeason(episodes: EpisodeWatch[]): { season: number; episodes: EpisodeWatch[] }[] {
  const out: { season: number; episodes: EpisodeWatch[] }[] = [];
  for (const e of episodes) {
    const last = out[out.length - 1];
    if (last && last.season === e.season) last.episodes.push(e);
    else out.push({ season: e.season, episodes: [e] });
  }
  return out;
}

function Fact({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <div style={{ fontSize: 22, fontWeight: 650, letterSpacing: "-0.01em" }}>{value}</div>
      <div style={{ fontSize: 12, color: "var(--color-text-secondary)" }}>{label}</div>
    </div>
  );
}

function Episodes({ detail }: { detail: Detail }) {
  return (
    <section style={{ ...card, paddingTop: 16 }}>
      <h2 style={sectionHeader}>Episodes watched</h2>
      <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
        {bySeason(detail.episodes).map((s) => (
          <div key={s.season} style={{ display: "flex", gap: 14, alignItems: "flex-start" }}>
            <div style={{ width: 70, fontSize: 12, color: "var(--color-text-secondary)", paddingTop: 8, flexShrink: 0 }}>
              {s.season === 0 ? "Specials" : `Season ${s.season}`}
            </div>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
              {s.episodes.map((e) => {
                const what = `Episode ${e.episode}, ${e.title}: ${formatPlays(e.plays)} by ${listNames(e.people)}${e.last_seen ? `, last ${timeAgo(e.last_seen)}` : ""}`;
                return (
                  <div
                    key={e.episode}
                    title={what}
                    aria-label={what}
                    role="img"
                    style={{
                      minWidth: 34,
                      height: 34,
                      padding: "0 6px",
                      borderRadius: 6,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      gap: 3,
                      fontSize: 12,
                      fontWeight: 600,
                      fontVariantNumeric: "tabular-nums",
                      background: "var(--chart-episodes)",
                      color: "#fff",
                    }}
                  >
                    {e.episode}
                    {e.plays > 1 && <span style={{ fontWeight: 400, opacity: 0.85 }}>×{e.plays}</span>}
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>
      <p style={{ fontSize: 12, color: "var(--color-text-muted)", margin: "14px 0 0" }}>
        Only episodes with a play are shown. A number after × is how many times it was played.
      </p>
    </section>
  );
}

function View({ detail }: { detail: Detail }) {
  const art = imageUrl(detail.art, "art");
  const isShow = detail.kind === "show";
  const tmdb = detail.tmdb_id ? `https://www.themoviedb.org/${isShow ? "tv" : "movie"}/${detail.tmdb_id}` : undefined;
  const last = detail.viewings[0];

  return (
    <>
      <header
        className="tk-rise"
        style={{
          position: "relative",
          overflow: "hidden",
          borderRadius: 12,
          border: "1px solid var(--color-border-subtle)",
          background: "var(--color-bg-surface)",
          marginTop: 14,
        }}
      >
        {art && (
          <img
            src={art}
            alt=""
            style={{ position: "absolute", inset: 0, width: "100%", height: "100%", objectFit: "cover", opacity: 0.38 }}
          />
        )}
        <div
          aria-hidden
          style={{
            position: "absolute",
            inset: 0,
            background:
              "linear-gradient(90deg, var(--color-bg-surface) 12%, transparent 110%), linear-gradient(0deg, var(--color-bg-surface) 0%, transparent 60%)",
          }}
        />
        <div style={{ position: "relative", display: "flex", flexWrap: "wrap", gap: 24, padding: 24, alignItems: "flex-end" }}>
          <Poster path={detail.poster} title={detail.title} width={170} radius={8} />
          <div style={{ minWidth: 0, flex: "1 1 320px" }}>
            <div style={{ fontSize: 12, letterSpacing: "0.08em", textTransform: "uppercase", color: "var(--color-text-secondary)" }}>
              {isShow ? "Show" : "Movie"}
            </div>
            <h1 style={{ margin: "4px 0 0", fontSize: 34, lineHeight: 1.1, fontWeight: 700, letterSpacing: "-0.02em" }}>
              {detail.title}
              {detail.year ? <span style={{ color: "var(--color-text-secondary)", fontWeight: 400 }}> {detail.year}</span> : null}
            </h1>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 28, marginTop: 20 }}>
              <Fact label={detail.amount.plays === 1 ? "play" : "plays"} value={detail.amount.plays.toLocaleString()} />
              <Fact label="running time watched" value={formatMinutes(detail.amount.minutes)} />
              {isShow && <Fact label={detail.episodes.length === 1 ? "episode" : "different episodes"} value={String(detail.episodes.length)} />}
              {last && <Fact label="last watched" value={timeAgo(last.watched_at)} />}
            </div>
            {tmdb && (
              <a
                href={tmdb}
                target="_blank"
                rel="noreferrer"
                style={{ display: "inline-flex", alignItems: "center", gap: 6, marginTop: 18, fontSize: 13, color: "var(--color-accent)" }}
              >
                About this {isShow ? "show" : "movie"} on TMDB <ExternalLink size={13} aria-hidden />
              </a>
            )}
          </div>
        </div>
      </header>

      <div style={{ display: "flex", flexDirection: "column", gap: 20, marginTop: 20 }}>
        <section className="tk-rise" style={{ animationDelay: "60ms" }}>
          <h2 style={sectionHeader}>Watched by</h2>
          <div className="tk-cards">
            {detail.people.map((p) => (
              <Link key={p.id} to={`/people/${p.id}`} className="tk-link" style={{ ...card, padding: 14, display: "flex", alignItems: "center", gap: 12 }}>
                <Avatar name={p.name} />
                <div style={{ minWidth: 0 }}>
                  <div className="tk-link-title" style={{ fontSize: 14, fontWeight: 600 }}>
                    {p.name}
                  </div>
                  <div style={{ fontSize: 12, color: "var(--color-text-muted)" }}>
                    {formatPlays(p.amount.plays)}
                    {p.last_seen ? ` · last ${timeAgo(p.last_seen)}` : ""}
                  </div>
                </div>
              </Link>
            ))}
          </div>
        </section>

        {isShow && detail.episodes.length > 0 && (
          <div className="tk-rise" style={{ animationDelay: "120ms" }}>
            <Episodes detail={detail} />
          </div>
        )}

        <section className="tk-rise" style={{ ...card, padding: 0, overflow: "hidden", animationDelay: "180ms" }}>
          <h2 style={{ ...sectionHeader, margin: 0, padding: "16px 20px 12px" }}>Every play</h2>
          <TableScroll minWidth={560}>
            <table style={{ width: "100%", borderCollapse: "collapse" }}>
              <thead>
                <tr>
                  <th style={th}>When</th>
                  <th style={th}>Who</th>
                  {isShow && <th style={th}>Episode</th>}
                  <th style={th}>Played on</th>
                </tr>
              </thead>
              <tbody>
                {detail.viewings.map((v, i) => (
                  <tr key={`${v.watched_at}${v.person_id}${i}`}>
                    <td style={{ ...td, whiteSpace: "nowrap" }}>
                      {formatDate(v.watched_at, true)}
                      <span style={{ color: "var(--color-text-muted)" }}> · {timeAgo(v.watched_at)}</span>
                    </td>
                    <td style={td}>
                      <Link to={`/people/${v.person_id}`} className="tk-link">
                        <span className="tk-link-title">{v.person_name}</span>
                      </Link>
                    </td>
                    {isShow && (
                      <td style={td}>
                        S{pad2(v.season)}E{pad2(v.episode)}
                        {v.episode_title ? <span style={{ color: "var(--color-text-muted)" }}> · {v.episode_title}</span> : null}
                      </td>
                    )}
                    <td style={td}>{v.player_name || <span style={{ color: "var(--color-text-muted)" }}>Unknown</span>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableScroll>
        </section>
      </div>
    </>
  );
}

export default function TitlePage({ kind }: { kind: "movie" | "show" }) {
  const { key = "" } = useParams();
  const detail = useDetail(kind, key);

  return (
    <div style={{ padding: 24, maxWidth: 1280 }}>
      <Link to="/" className="tk-link" style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13, color: "var(--color-text-secondary)" }}>
        <ArrowLeft size={14} aria-hidden /> <span className="tk-link-title">Dashboard</span>
      </Link>
      {detail.isLoading && <p style={{ fontSize: 13, color: "var(--color-text-secondary)" }}>Loading…</p>}
      {detail.error && (
        <div role="alert" style={{ ...card, color: "var(--color-danger)", fontSize: 13, marginTop: 14 }}>
          {detail.error.message}
        </div>
      )}
      {detail.data && <View detail={detail.data} />}
    </div>
  );
}

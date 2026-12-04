import { useState } from "react";
import { Link } from "react-router-dom";
import { card, sectionHeader } from "@/lib/styles";
import { formatDate, timeAgo } from "@/lib/utils";
import {
  WEEKDAYS,
  WEEKDAY_NAMES,
  formatDay,
  formatHour,
  formatMeasured,
  formatMinutes,
  listNames,
  measured,
  pad2,
  type Measure,
} from "@/lib/format";
import { usePeople } from "@/api/plays";
import { imageUrl, useSlice, useStats, type Bucket, type SliceParam, type SlicePlay, type Split, type Stats, type TopTitle } from "@/api/stats";
import ColumnChart, { Legend, type ChartColumn, type ChartSeries } from "@/components/ColumnChart";
import Poster from "@/components/Poster";

const RANGES = [
  { days: 7, label: "7 days", words: "in the last 7 days" },
  { days: 30, label: "30 days", words: "in the last 30 days" },
  { days: 90, label: "90 days", words: "in the last 90 days" },
  { days: 0, label: "All time", words: "on record" },
];

// Bottom of the stack first.
const SERIES: ChartSeries[] = [
  { label: "Episodes", color: "var(--chart-episodes)" },
  { label: "Movies", color: "var(--chart-movies)" },
];

function values(s: Split, measure: Measure): number[] {
  return [measured(s.episodes, measure), measured(s.movies, measure)];
}

/** Names a column under the axis on about eight of them, evenly spread. */
function sparse(i: number, n: number): boolean {
  const every = Math.max(1, Math.ceil(n / 8));
  return i % every === 0;
}

export function bucketColumns(buckets: Bucket[], unit: "day" | "week", measure: Measure): ChartColumn[] {
  return buckets.map((b, i) => ({
    key: b.start,
    label: unit === "week" ? `Week of ${formatDay(b.start)}` : formatDay(b.start, true),
    tick: sparse(i, buckets.length) ? formatDay(b.start) : undefined,
    values: values(b, measure),
  }));
}

function Segmented<T extends string | number>({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: { value: T; label: string }[];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      style={{
        display: "inline-flex",
        padding: 2,
        borderRadius: 8,
        background: "var(--color-bg-elevated)",
        border: "1px solid var(--color-border-subtle)",
      }}
    >
      {options.map((o) => {
        const on = o.value === value;
        return (
          <button
            key={String(o.value)}
            type="button"
            aria-pressed={on}
            onClick={() => onChange(o.value)}
            style={{
              height: 28,
              padding: "0 12px",
              fontSize: 12,
              fontWeight: on ? 600 : 500,
              borderRadius: 6,
              border: 0,
              cursor: "pointer",
              background: on ? "var(--color-accent)" : "transparent",
              color: on ? "var(--color-accent-fg)" : "var(--color-text-secondary)",
            }}
          >
            {o.label}
          </button>
        );
      })}
    </div>
  );
}

function Tile({ label, value, note, hero }: { label: string; value: string; note?: string; hero?: boolean }) {
  return (
    <div style={{ ...card, padding: hero ? "20px 22px" : "16px 18px", display: "flex", flexDirection: "column" }}>
      <div style={{ fontSize: 12, color: "var(--color-text-secondary)" }}>{label}</div>
      <div
        style={{
          fontSize: hero ? 56 : 26,
          lineHeight: 1.05,
          fontWeight: 650,
          letterSpacing: "-0.02em",
          marginTop: 4,
          color: "var(--color-text-primary)",
        }}
      >
        {value}
      </div>
      {note && <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 4 }}>{note}</div>}
    </div>
  );
}

function ChartCard({ title, children, legend = true }: { title: string; children: React.ReactNode; legend?: boolean }) {
  return (
    <section style={{ ...card, paddingTop: 16 }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, marginBottom: 34 }}>
        <h2 style={{ ...sectionHeader, margin: 0 }}>{title}</h2>
        {legend && <Legend series={[...SERIES].reverse()} />}
      </div>
      {children}
    </section>
  );
}

/** A column someone clicked: which one, and what to call it. */
interface Pick {
  slice: SliceParam;
  label: string;
  /** The period and person it was picked under; a change of either closes it. */
  scope: string;
}

function slicePlayLink(p: SlicePlay): string | undefined {
  if (p.kind === "movie") return `/movies/${p.title_id}`;
  return p.show_key ? `/shows/${p.show_key}` : undefined;
}

/** What was played in the column picked, under its chart. */
function SlicePanel({ days, personId, pick, onClose }: { days: number; personId: string; pick: Pick; onClose: () => void }) {
  const slice = useSlice(days, personId, pick.slice);
  const plays = slice.data?.plays ?? [];
  return (
    <section
      aria-label={`Played ${pick.label}`}
      style={{ marginTop: 16, paddingTop: 14, borderTop: "1px solid var(--color-border-subtle)" }}
    >
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 12, marginBottom: 8 }}>
        <h3 style={{ margin: 0, fontSize: 13, fontWeight: 600 }}>
          {pick.label}
          {slice.data && (
            <span style={{ color: "var(--color-text-muted)", fontWeight: 400 }}>
              {" "}
              · {plays.length} {plays.length === 1 ? "play" : "plays"}
            </span>
          )}
        </h3>
        <button
          type="button"
          onClick={onClose}
          style={{ border: 0, background: "none", padding: 0, fontSize: 12, cursor: "pointer", color: "var(--color-text-secondary)" }}
        >
          Close
        </button>
      </div>
      {slice.isLoading && <p style={{ fontSize: 13, color: "var(--color-text-secondary)", margin: 0 }}>Loading…</p>}
      {slice.error && (
        <p role="alert" style={{ fontSize: 13, color: "var(--color-danger)", margin: 0 }}>
          Could not load the plays: {slice.error.message}
        </p>
      )}
      {slice.data && plays.length === 0 && (
        <p style={{ fontSize: 13, color: "var(--color-text-secondary)", margin: 0 }}>Nothing was played then.</p>
      )}
      <ul style={{ listStyle: "none", margin: 0, padding: 0, maxHeight: 320, overflowY: "auto" }}>
        {plays.map((p) => {
          const episode = p.kind === "episode";
          const main = episode ? p.show_title || p.title : p.title;
          const detail = episode ? `S${pad2(p.season)}E${pad2(p.episode)} · ${p.title}` : p.year ? String(p.year) : "";
          return (
            <li key={p.id}>
              <MaybeLink
                to={slicePlayLink(p)}
                className="tk-row"
                style={{ display: "flex", alignItems: "center", gap: 12, padding: "6px 8px", margin: "0 -8px" }}
              >
                <Poster path={p.poster} title={main} width={30} radius={3} />
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div className="tk-link-title" style={{ fontSize: 13, fontWeight: 550, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {main}
                  </div>
                  <div style={{ fontSize: 12, color: "var(--color-text-muted)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {detail}
                  </div>
                </div>
                <div style={{ textAlign: "right", fontSize: 12, whiteSpace: "nowrap" }}>
                  <div>{p.person_name}</div>
                  <div style={{ color: "var(--color-text-muted)" }}>{formatDate(p.watched_at, true)}</div>
                </div>
              </MaybeLink>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function titleLink(t: TopTitle): string | undefined {
  if (!t.key) return undefined;
  return t.kind === "movie" ? `/movies/${t.key}` : `/shows/${t.key}`;
}

function MaybeLink({ to, children, className, style }: { to?: string; children: React.ReactNode; className?: string; style?: React.CSSProperties }) {
  if (!to) return <div style={style}>{children}</div>;
  return (
    <Link to={to} className={`tk-link ${className ?? ""}`} style={style}>
      {children}
    </Link>
  );
}

function TopList({
  title,
  kind,
  items,
  measure,
  color,
}: {
  title: string;
  kind: "movie" | "show";
  items: TopTitle[];
  measure: Measure;
  color: string;
}) {
  const most = Math.max(1, ...items.map((t) => measured(t.amount, measure)));
  return (
    <section style={{ ...card, paddingTop: 16 }}>
      <h2 style={sectionHeader}>{title}</h2>
      {items.length === 0 && (
        <p style={{ fontSize: 13, color: "var(--color-text-secondary)", margin: 0 }}>
          {kind === "movie" ? "No movies watched in this period." : "No shows watched in this period."}
        </p>
      )}
      <ol style={{ listStyle: "none", margin: 0, padding: 0, display: "flex", flexDirection: "column", gap: 2 }}>
        {items.map((t, i) => {
          const v = measured(t.amount, measure);
          return (
            <li key={`${t.key ?? ""}${t.title}`}>
              <MaybeLink
                to={titleLink(t)}
                className="tk-row"
                style={{ display: "flex", alignItems: "center", gap: 12, padding: "6px 8px", margin: "0 -8px" }}
              >
                <span style={{ width: 16, textAlign: "right", fontSize: 13, fontWeight: 600, color: "var(--color-text-muted)", fontVariantNumeric: "tabular-nums" }}>
                  {i + 1}
                </span>
                <Poster path={t.poster} title={t.title} width={38} radius={4} />
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div className="tk-link-title" style={{ fontSize: 13, fontWeight: 550, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {t.title}
                    {t.year ? <span style={{ color: "var(--color-text-muted)", fontWeight: 400 }}> {t.year}</span> : null}
                  </div>
                  <div style={{ fontSize: 12, color: "var(--color-text-muted)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                    {listNames(t.people)}
                    {t.last_seen ? ` · ${timeAgo(t.last_seen)}` : ""}
                  </div>
                  <div aria-hidden style={{ height: 4, borderRadius: 2, marginTop: 6, background: "var(--color-bg-subtle)" }}>
                    <div style={{ width: `${(v / most) * 100}%`, height: "100%", borderRadius: 2, background: color }} />
                  </div>
                </div>
                <span style={{ fontSize: 13, fontWeight: 600, whiteSpace: "nowrap", fontVariantNumeric: "tabular-nums" }}>
                  {formatMeasured(v, measure)}
                </span>
              </MaybeLink>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

function initial(name: string): string {
  return (name.trim()[0] ?? "?").toUpperCase();
}

export function Avatar({ name, size = 36 }: { name: string; size?: number }) {
  return (
    <div
      aria-hidden
      style={{
        width: size,
        height: size,
        borderRadius: "50%",
        flexShrink: 0,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        fontSize: size * 0.42,
        fontWeight: 650,
        background: "var(--color-accent-muted)",
        color: "var(--color-accent)",
      }}
    >
      {initial(name)}
    </div>
  );
}

function People({ stats, measure }: { stats: Stats; measure: Measure }) {
  return (
    <section>
      <h2 style={sectionHeader}>Who watched</h2>
      <div className="tk-cards">
        {stats.people.map((p) => {
          const total = p.movies + p.episodes || 1;
          return (
            <Link key={p.id} to={`/people/${p.id}`} className="tk-link" style={{ ...card, padding: 16, display: "block" }}>
              <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
                <Avatar name={p.name} />
                <div style={{ minWidth: 0 }}>
                  <div className="tk-link-title" style={{ fontSize: 14, fontWeight: 600 }}>
                    {p.name}
                  </div>
                  <div style={{ fontSize: 12, color: "var(--color-text-muted)" }}>
                    {p.last_seen ? `Last watched ${timeAgo(p.last_seen)}` : ""}
                  </div>
                </div>
                <div style={{ marginLeft: "auto", fontSize: 18, fontWeight: 650, whiteSpace: "nowrap" }}>
                  {formatMeasured(measured(p.amount, measure), measure)}
                </div>
              </div>
              <div
                role="img"
                aria-label={`${p.episodes} episodes and ${p.movies} movies`}
                style={{ display: "flex", gap: 2, height: 6, marginTop: 14 }}
              >
                {p.episodes > 0 && (
                  <div style={{ width: `${(p.episodes / total) * 100}%`, borderRadius: 3, background: "var(--chart-episodes)" }} />
                )}
                {p.movies > 0 && (
                  <div style={{ width: `${(p.movies / total) * 100}%`, borderRadius: 3, background: "var(--chart-movies)" }} />
                )}
              </div>
              <div style={{ fontSize: 12, color: "var(--color-text-secondary)", marginTop: 8 }}>
                {p.episodes} {p.episodes === 1 ? "episode" : "episodes"} · {p.movies} {p.movies === 1 ? "movie" : "movies"}
              </div>
            </Link>
          );
        })}
      </div>
    </section>
  );
}

function Players({ stats, measure }: { stats: Stats; measure: Measure }) {
  const most = Math.max(1, ...stats.players.map((p) => measured(p.amount, measure)));
  return (
    <section style={{ ...card, paddingTop: 16 }}>
      <h2 style={sectionHeader}>Played on</h2>
      {stats.players.length === 0 && (
        <p style={{ fontSize: 13, color: "var(--color-text-secondary)", margin: 0 }}>No players named in this period.</p>
      )}
      <ul style={{ listStyle: "none", margin: 0, padding: 0, display: "flex", flexDirection: "column", gap: 12 }}>
        {stats.players.map((p) => {
          const v = measured(p.amount, measure);
          return (
            <li key={`${p.name}/${p.platform ?? ""}`}>
              <div style={{ display: "flex", justifyContent: "space-between", gap: 12, fontSize: 13 }}>
                <span style={{ minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                  {p.name || p.platform}
                  {p.platform && p.platform !== p.name && (
                    <span style={{ color: "var(--color-text-muted)" }}> {p.platform}</span>
                  )}
                </span>
                <strong style={{ fontWeight: 600, whiteSpace: "nowrap" }}>{formatMeasured(v, measure)}</strong>
              </div>
              <div aria-hidden style={{ height: 4, borderRadius: 2, marginTop: 6, background: "var(--color-bg-subtle)" }}>
                <div style={{ width: `${(v / most) * 100}%`, height: "100%", borderRadius: 2, background: "var(--color-text-secondary)" }} />
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function Recent({ items }: { items: TopTitle[] }) {
  if (items.length === 0) return null;
  return (
    <section>
      <h2 style={sectionHeader}>Recently watched</h2>
      <div className="tk-strip">
        {items.map((t) => {
          return (
            <MaybeLink key={`${t.kind}${t.key ?? ""}${t.title}`} to={titleLink(t)} style={{ width: 124, display: "block" }}>
              <div className="tk-lift">
                <Poster path={t.poster} title={t.title} width={124} />
              </div>
              <div className="tk-link-title" style={{ fontSize: 13, fontWeight: 550, marginTop: 8, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {t.title}
              </div>
              <div style={{ fontSize: 12, color: "var(--color-text-muted)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {listNames(t.people)}
                {t.last_seen ? ` · ${timeAgo(t.last_seen)}` : ""}
              </div>
            </MaybeLink>
          );
        })}
      </div>
    </section>
  );
}

/** The latest thing watched, across the top of the page with its backdrop. */
function Marquee({ item }: { item: TopTitle }) {
  const art = imageUrl(item.art, "art");
  return (
    <MaybeLink
      to={titleLink(item)}
      style={{
        position: "relative",
        display: "block",
        overflow: "hidden",
        borderRadius: 12,
        border: "1px solid var(--color-border-subtle)",
        background: "var(--color-bg-surface)",
      }}
    >
      {art && (
        <img
          src={art}
          alt=""
          style={{ position: "absolute", inset: 0, width: "100%", height: "100%", objectFit: "cover", objectPosition: "center 25%", opacity: 0.5 }}
        />
      )}
      <div
        aria-hidden
        style={{
          position: "absolute",
          inset: 0,
          background: "linear-gradient(90deg, var(--color-bg-surface) 8%, transparent 95%)",
        }}
      />
      <div style={{ position: "relative", display: "flex", alignItems: "center", gap: 20, padding: 20 }}>
        <div className="tk-lift">
          <Poster path={item.poster} title={item.title} width={104} />
        </div>
        <div style={{ minWidth: 0 }}>
          <div style={{ fontSize: 11, fontWeight: 600, letterSpacing: "0.1em", textTransform: "uppercase", color: "var(--color-accent)" }}>
            Last watched
          </div>
          <div className="tk-link-title" style={{ fontSize: 30, lineHeight: 1.1, fontWeight: 700, letterSpacing: "-0.02em", marginTop: 6 }}>
            {item.title}
            {item.year ? <span style={{ color: "var(--color-text-secondary)", fontWeight: 400 }}> {item.year}</span> : null}
          </div>
          <div style={{ fontSize: 13, color: "var(--color-text-secondary)", marginTop: 8 }}>
            {listNames(item.people)}
            {item.last_seen ? ` · ${timeAgo(item.last_seen)}` : ""}
          </div>
        </div>
      </div>
    </MaybeLink>
  );
}

interface StatsViewProps {
  /**
   * Only this person's plays, on a page that is about them. When absent
   * the page offers a choice of person, starting with everyone.
   */
  personId?: string;
}

/**
 * The summary of a period: totals, when things were watched, what was
 * watched most, and by whom. One period and one measure scope all of it.
 */
export default function StatsView({ personId: fixedPerson }: StatsViewProps) {
  const [chosenPerson, setChosenPerson] = useState("");
  const personId = fixedPerson ?? chosenPerson;
  const people = usePeople();
  const [days, setDays] = useState(90);
  const [measure, setMeasure] = useState<Measure>("plays");
  const stats = useStats(days, personId);
  const range = RANGES.find((r) => r.days === days) ?? RANGES[2];

  // One column is open at a time, and only for the period and person it
  // was picked under.
  const scope = `${days}/${personId}`;
  const [picked, setPicked] = useState<Pick | null>(null);
  const pick = picked?.scope === scope ? picked : null;
  const toggle = (slice: SliceParam, label: string) =>
    setPicked(pick?.slice === slice ? null : { slice, label, scope });
  const panel = (kind: "bucket" | "weekday" | "hour") =>
    pick?.slice.startsWith(`${kind}=`) ? (
      <SlicePanel days={days} personId={personId} pick={pick} onClose={() => setPicked(null)} />
    ) : null;
  const selectedIn = (kind: "bucket" | "weekday" | "hour", keys: string[]) =>
    pick?.slice.startsWith(`${kind}=`) ? keys.indexOf(pick.slice.slice(kind.length + 1)) : null;
  const format = (v: number) => formatMeasured(v, measure);

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 20 }}>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 10, alignItems: "center" }}>
        <Segmented label="Period" value={days} onChange={setDays} options={RANGES.map((r) => ({ value: r.days, label: r.label }))} />
        {fixedPerson === undefined && (people.data?.people.length ?? 0) > 0 && (
          <select
            aria-label="Person"
            value={chosenPerson}
            onChange={(e) => setChosenPerson(e.target.value)}
            style={{
              height: 34,
              padding: "0 10px",
              fontSize: 12,
              fontWeight: 500,
              borderRadius: 8,
              border: "1px solid var(--color-border-subtle)",
              background: chosenPerson ? "var(--color-accent-muted)" : "var(--color-bg-elevated)",
              color: "var(--color-text-primary)",
            }}
          >
            <option value="">Everyone</option>
            {people.data?.people.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        )}
        <Segmented
          label="Count by"
          value={measure}
          onChange={setMeasure}
          options={[
            { value: "plays", label: "Plays" },
            { value: "time", label: "Time" },
          ]}
        />
      </div>

      {stats.error && (
        <div role="alert" style={{ ...card, color: "var(--color-danger)", fontSize: 13 }}>
          Could not load the summary: {stats.error.message}
        </div>
      )}
      {stats.isLoading && <p style={{ fontSize: 13, color: "var(--color-text-secondary)" }}>Loading…</p>}

      {stats.data && (
        <div style={{ display: "flex", flexDirection: "column", gap: 20, opacity: stats.isPlaceholderData ? 0.6 : 1, transition: "opacity 120ms" }}>
          {stats.data.recent[0] && (
            <div className="tk-rise">
              <Marquee item={stats.data.recent[0]} />
            </div>
          )}
          <div className="tk-tiles tk-rise" style={{ animationDelay: "40ms" }}>
            <Tile hero label={`Plays ${range.words}`} value={stats.data.total.plays.toLocaleString()} />
            <Tile label="Time watched" value={formatMinutes(stats.data.total.minutes)} note="Running time of what was finished" />
            <Tile label="Episodes" value={stats.data.episodes.plays.toLocaleString()} note={formatMinutes(stats.data.episodes.minutes)} />
            <Tile label="Movies" value={stats.data.movies.plays.toLocaleString()} note={formatMinutes(stats.data.movies.minutes)} />
            <Tile label="Different titles" value={stats.data.titles.toLocaleString()} note="Movies and shows" />
          </div>

          {stats.data.total.plays === 0 ? (
            <p style={{ fontSize: 13, color: "var(--color-text-secondary)" }}>
              Nothing was watched {range.words === "on record" ? "yet" : range.words}.
            </p>
          ) : (
            <>
              <div className="tk-rise" style={{ animationDelay: "60ms" }}>
                <ChartCard title={stats.data.bucket_unit === "week" ? "Week by week" : "Day by day"}>
                  <ColumnChart
                    title={`${measure === "plays" ? "Plays" : "Time watched"} ${stats.data.bucket_unit === "week" ? "per week" : "per day"}`}
                    series={SERIES}
                    columns={bucketColumns(stats.data.buckets, stats.data.bucket_unit, measure)}
                    format={format}
                    height={190}
                    selected={selectedIn("bucket", stats.data.buckets.map((b) => b.start))}
                    onSelect={(i) => {
                      const b = stats.data.buckets[i];
                      if (!b) return;
                      toggle(
                        `bucket=${b.start}`,
                        stats.data.bucket_unit === "week" ? `Week of ${formatDay(b.start)}` : formatDay(b.start, true),
                      );
                    }}
                  />
                  {panel("bucket")}
                </ChartCard>
              </div>

              <div className="tk-two tk-rise" style={{ animationDelay: "120ms", alignItems: "start" }}>
                <ChartCard title="By day of the week">
                  <ColumnChart
                    title={`${measure === "plays" ? "Plays" : "Time watched"} by day of the week`}
                    series={SERIES}
                    columns={stats.data.weekdays.map((d, i) => ({
                      key: WEEKDAYS[i] ?? String(i),
                      label: WEEKDAYS[i] ?? "",
                      tick: WEEKDAYS[i],
                      values: values(d, measure),
                    }))}
                    format={format}
                    selected={selectedIn("weekday", ["0", "1", "2", "3", "4", "5", "6"])}
                    onSelect={(i) => toggle(`weekday=${i}`, `${WEEKDAY_NAMES[i] ?? ""}s`)}
                  />
                  {panel("weekday")}
                </ChartCard>
                <ChartCard title="By time of day">
                  <ColumnChart
                    title={`${measure === "plays" ? "Plays" : "Time watched"} by the hour they finished`}
                    series={SERIES}
                    columns={stats.data.hours.map((h, i) => ({
                      key: String(i),
                      label: `${formatHour(i)} to ${formatHour((i + 1) % 24)}`,
                      tick: i % 6 === 0 ? formatHour(i) : undefined,
                      values: values(h, measure),
                    }))}
                    format={format}
                    selected={selectedIn("hour", Array.from({ length: 24 }, (_, h) => String(h)))}
                    onSelect={(i) => toggle(`hour=${i}`, `Finished between ${formatHour(i)} and ${formatHour((i + 1) % 24)}`)}
                  />
                  {panel("hour")}
                </ChartCard>
              </div>

              <div className="tk-rise" style={{ animationDelay: "180ms" }}>
                <Recent items={stats.data.recent} />
              </div>

              <div className="tk-two tk-rise" style={{ animationDelay: "240ms" }}>
                <TopList title="Most watched shows" kind="show" items={stats.data.top_shows} measure={measure} color="var(--chart-episodes)" />
                <TopList title="Most watched movies" kind="movie" items={stats.data.top_movies} measure={measure} color="var(--chart-movies)" />
              </div>

              <div className="tk-two tk-rise" style={{ animationDelay: "300ms", alignItems: "start" }}>
                {personId === "" ? <People stats={stats.data} measure={measure} /> : <div />}
                <Players stats={stats.data} measure={measure} />
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}


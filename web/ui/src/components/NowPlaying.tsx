import { Pause, Play as PlayIcon } from "lucide-react";
import { sectionHeader } from "@/lib/styles";
import { pad2 } from "@/lib/format";
import { imageUrl, useNow, type Playing } from "@/api/stats";
import Poster from "@/components/Poster";

/** 728000 ms as "12:08"; over an hour as "1:02:08". */
export function clock(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  return h > 0 ? `${h}:${pad2(m)}:${pad2(s)}` : `${m}:${pad2(s)}`;
}

function PlayingCard({ p }: { p: Playing }) {
  const art = imageUrl(p.art, "art");
  const done = p.duration_ms > 0 ? Math.min(100, (p.position_ms / p.duration_ms) * 100) : 0;
  const paused = p.state === "paused";
  const main = p.kind === "episode" ? p.show_title || p.title : p.title;
  const detail =
    p.kind === "episode" ? `S${pad2(p.season)}E${pad2(p.episode)} · ${p.title}` : p.year ? String(p.year) : "";
  const how = [p.player_name || p.platform, p.resolution ? `${p.resolution}${/^\d+$/.test(p.resolution) ? "p" : ""}` : "", p.transcoding ? "Transcoding" : "Direct"]
    .filter(Boolean)
    .join(" · ");

  return (
    <article
      style={{
        position: "relative",
        overflow: "hidden",
        borderRadius: 10,
        border: "1px solid var(--color-border-subtle)",
        background: "var(--color-bg-surface)",
        minHeight: 150,
      }}
    >
      {art && (
        <img
          src={art}
          alt=""
          style={{ position: "absolute", inset: 0, width: "100%", height: "100%", objectFit: "cover", opacity: 0.32 }}
        />
      )}
      <div
        aria-hidden
        style={{
          position: "absolute",
          inset: 0,
          background: "linear-gradient(90deg, var(--color-bg-surface) 18%, transparent 120%)",
        }}
      />
      <div style={{ position: "relative", display: "flex", gap: 14, padding: 14 }}>
        <Poster path={p.poster} title={main} width={80} />
        <div style={{ minWidth: 0, flex: 1, display: "flex", flexDirection: "column" }}>
          <div style={{ fontSize: 15, fontWeight: 650, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{main}</div>
          <div style={{ fontSize: 12, color: "var(--color-text-secondary)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
            {detail}
          </div>
          <div style={{ fontSize: 13, marginTop: 8, display: "flex", alignItems: "center", gap: 6 }}>
            {paused ? <Pause size={13} aria-hidden /> : <PlayIcon size={13} aria-hidden />}
            <strong style={{ fontWeight: 600 }}>{p.person_name}</strong>
            <span style={{ color: "var(--color-text-secondary)" }}>{paused ? "has it paused" : "is watching"}</span>
          </div>
          <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 2 }}>{how}</div>
          <div style={{ marginTop: "auto", paddingTop: 10 }}>
            <div
              role="progressbar"
              aria-label="How far in"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(done)}
              style={{ height: 4, borderRadius: 2, background: "var(--color-border-default)" }}
            >
              <div style={{ width: `${done}%`, height: "100%", borderRadius: 2, background: "var(--color-accent)" }} />
            </div>
            <div style={{ display: "flex", justifyContent: "space-between", fontSize: 11, color: "var(--color-text-muted)", marginTop: 4, fontVariantNumeric: "tabular-nums" }}>
              <span>{clock(p.position_ms)}</span>
              <span>{clock(p.duration_ms)}</span>
            </div>
          </div>
        </div>
      </div>
    </article>
  );
}

/** What is playing right now. Takes no room when nothing is. */
export default function NowPlaying() {
  const now = useNow();
  const playing = now.data?.playing ?? [];
  if (playing.length === 0) return null;
  return (
    <section>
      <h2 style={{ ...sectionHeader, display: "flex", alignItems: "center", gap: 8, marginBottom: 12 }}>
        <span aria-hidden className="tk-live" style={{ width: 8, height: 8, borderRadius: "50%", background: "var(--color-success)" }} />
        Now playing
      </h2>
      <div className="tk-now">
        {playing.map((p) => (
          <PlayingCard key={p.key} p={p} />
        ))}
      </div>
    </section>
  );
}

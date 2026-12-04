import { useState } from "react";
import { niceCeil } from "@/lib/format";

export interface ChartSeries {
  label: string;
  /** A CSS colour; the same thing keeps the same colour on every chart. */
  color: string;
}

export interface ChartColumn {
  key: string;
  /** Full name of the column, for the tooltip and the table. */
  label: string;
  /** Short name under the axis; left out on columns that show none. */
  tick?: string;
  /** One value per series, in series order (bottom of the stack first). */
  values: number[];
}

interface ColumnChartProps {
  /** What the chart shows, for screen readers. */
  title: string;
  series: ChartSeries[];
  columns: ChartColumn[];
  /** Turns a value into words: "3 plays", "2.4 h". */
  format: (value: number) => string;
  /** Turns an axis value into a short label. */
  formatTick?: (value: number) => string;
  height?: number;
  /** The column whose details are open below the chart, if any. */
  selected?: number | null;
  /** Called with a column's index when it is clicked, or chosen with Enter. */
  onSelect?: (index: number) => void;
}

const AXIS = 34;

/**
 * Stacked columns on one shared axis. Hovering or arrowing along the
 * chart shows every series' value for that column; the same numbers are
 * in a table for screen readers.
 */
export default function ColumnChart({
  title,
  series,
  columns,
  format,
  formatTick,
  height = 170,
  selected = null,
  onSelect,
}: ColumnChartProps) {
  const [active, setActive] = useState<number | null>(null);

  const totals = columns.map((c) => c.values.reduce((a, b) => a + b, 0));
  const top = niceCeil(Math.max(0, ...totals));
  const tick = formatTick ?? ((v: number) => String(Number(v.toFixed(1))));
  const n = columns.length;
  const current = active !== null ? columns[active] : undefined;

  const move = (delta: number) => {
    if (n === 0) return;
    setActive((i) => Math.min(n - 1, Math.max(0, (i ?? (delta > 0 ? -1 : n)) + delta)));
  };

  return (
    <div>
      <div style={{ display: "flex", gap: 6 }}>
        {/* Axis values */}
        <div
          aria-hidden
          style={{
            width: AXIS,
            height,
            position: "relative",
            flexShrink: 0,
            fontSize: 10,
            color: "var(--color-text-muted)",
            fontVariantNumeric: "tabular-nums",
          }}
        >
          {[1, 0.5, 0].map((f) => (
            <span key={f} style={{ position: "absolute", right: 0, top: `${(1 - f) * 100}%`, transform: "translateY(-50%)" }}>
              {tick(top * f)}
            </span>
          ))}
        </div>

        {/* Plot */}
        <div
          role="group"
          aria-label={title}
          tabIndex={0}
          className="tk-plot"
          onKeyDown={(e) => {
            if (e.key === "ArrowRight") move(1);
            else if (e.key === "ArrowLeft") move(-1);
            else if (e.key === "Escape") setActive(null);
            else if ((e.key === "Enter" || e.key === " ") && onSelect && active !== null) onSelect(active);
            else return;
            e.preventDefault();
          }}
          onBlur={() => setActive(null)}
          onPointerLeave={() => setActive(null)}
          style={{ flex: 1, minWidth: 0, height, position: "relative", outlineOffset: 4, borderRadius: 4 }}
        >
          {[0, 0.5, 1].map((f) => (
            <div
              key={f}
              aria-hidden
              style={{
                position: "absolute",
                left: 0,
                right: 0,
                top: `${f * 100}%`,
                height: 1,
                background: "var(--color-border-subtle)",
              }}
            />
          ))}

          <div style={{ position: "absolute", inset: 0, display: "flex" }}>
            {columns.map((c, i) => (
              <div
                key={c.key}
                onPointerEnter={() => setActive(i)}
                onPointerDown={() => setActive(i)}
                onClick={onSelect ? () => onSelect(i) : undefined}
                data-selected={selected === i || undefined}
                style={{
                  cursor: onSelect ? "pointer" : undefined,
                  boxShadow: selected === i ? "inset 0 0 0 1px var(--color-border-strong)" : undefined,
                  flex: 1,
                  minWidth: 0,
                  display: "flex",
                  flexDirection: "column-reverse",
                  alignItems: "center",
                  gap: 2,
                  background: selected === i ? "var(--color-bg-subtle)" : active === i ? "var(--color-bg-elevated)" : "transparent",
                  borderRadius: 4,
                }}
              >
                {c.values.map((v, s) => {
                  if (v <= 0) return null;
                  const last = c.values.slice(s + 1).every((x) => x <= 0);
                  return (
                    <div
                      key={s}
                      style={{
                        width: "min(24px, 68%)",
                        height: `${(v / top) * 100}%`,
                        minHeight: 3,
                        flexShrink: 0,
                        background: series[s]?.color,
                        borderRadius: last ? "4px 4px 0 0" : 0,
                        filter: active === i ? "brightness(1.15)" : undefined,
                      }}
                    />
                  );
                })}
              </div>
            ))}
          </div>

          {current && active !== null && (
            <div
              role="status"
              style={{
                position: "absolute",
                bottom: "100%",
                left: `${((active + 0.5) / n) * 100}%`,
                transform: `translateX(${active < n * 0.2 ? "-12%" : active > n * 0.8 ? "-88%" : "-50%"})`,
                marginBottom: 6,
                padding: "8px 10px",
                borderRadius: 6,
                background: "var(--color-bg-elevated)",
                border: "1px solid var(--color-border-default)",
                boxShadow: "var(--shadow-card)",
                fontSize: 12,
                whiteSpace: "nowrap",
                pointerEvents: "none",
                zIndex: 5,
              }}
            >
              <div style={{ color: "var(--color-text-secondary)", marginBottom: 4 }}>{current.label}</div>
              {series.map((s, si) => (
                <div key={s.label} style={{ display: "flex", alignItems: "center", gap: 6 }}>
                  <span aria-hidden style={{ width: 10, height: 2, borderRadius: 1, background: s.color }} />
                  <strong style={{ color: "var(--color-text-primary)", fontWeight: 600 }}>
                    {format(current.values[si] ?? 0)}
                  </strong>
                  <span style={{ color: "var(--color-text-secondary)" }}>{s.label.toLowerCase()}</span>
                </div>
              ))}
              {onSelect && (
                <div style={{ color: "var(--color-text-muted)", marginTop: 4, fontSize: 11 }}>
                  {selected === active ? "Click to close" : "Click to see what was played"}
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      {/* Column names */}
      <div aria-hidden style={{ display: "flex", marginLeft: AXIS + 6, marginTop: 6, height: 14 }}>
        {columns.map((c) => (
          <div key={c.key} style={{ flex: 1, minWidth: 0, position: "relative" }}>
            {c.tick && (
              <span
                style={{
                  position: "absolute",
                  left: "50%",
                  transform: "translateX(-50%)",
                  fontSize: 10,
                  color: "var(--color-text-muted)",
                  whiteSpace: "nowrap",
                }}
              >
                {c.tick}
              </span>
            )}
          </div>
        ))}
      </div>

      <table className="tk-sr">
        <caption>{title}</caption>
        <thead>
          <tr>
            <th scope="col">When</th>
            {series.map((s) => (
              <th key={s.label} scope="col">
                {s.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {columns.map((c) => (
            <tr key={c.key}>
              <th scope="row">{c.label}</th>
              {series.map((s, si) => (
                <td key={s.label}>{format(c.values[si] ?? 0)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The key to a chart's colours. */
export function Legend({ series }: { series: ChartSeries[] }) {
  return (
    <div style={{ display: "flex", gap: 12, fontSize: 12, color: "var(--color-text-secondary)" }}>
      {series.map((s) => (
        <span key={s.label} style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
          <span aria-hidden style={{ width: 10, height: 10, borderRadius: 2, background: s.color }} />
          {s.label}
        </span>
      ))}
    </div>
  );
}

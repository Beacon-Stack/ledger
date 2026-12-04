import { useState } from "react";
import { Clapperboard } from "lucide-react";
import { imageUrl } from "@/api/stats";

interface PosterProps {
  /** Picture path from the API; absent when the title has none. */
  path?: string;
  title: string;
  width: number | string;
  radius?: number;
}

/**
 * A movie's or show's poster at 2:3. Without a picture (none on the
 * media server, or the title is gone from it) it shows the title on a
 * plain card, so a row of posters keeps its shape.
 */
export default function Poster({ path, title, width, radius = 6 }: PosterProps) {
  const [failed, setFailed] = useState(false);
  const src = failed ? undefined : imageUrl(path, "poster");
  return (
    <div
      style={{
        width,
        aspectRatio: "2 / 3",
        borderRadius: radius,
        overflow: "hidden",
        flexShrink: 0,
        background: "linear-gradient(160deg, var(--color-bg-subtle), var(--color-bg-elevated))",
        boxShadow: "0 6px 18px rgba(0,0,0,0.35)",
        position: "relative",
      }}
    >
      {src ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          onError={() => setFailed(true)}
          style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
        />
      ) : (
        <div
          aria-hidden
          style={{
            position: "absolute",
            inset: 0,
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            justifyContent: "center",
            gap: 6,
            padding: 6,
            color: "var(--color-text-muted)",
            textAlign: "center",
            fontSize: 11,
            lineHeight: 1.25,
            overflow: "hidden",
          }}
        >
          <Clapperboard size={18} strokeWidth={1.5} />
          {typeof width === "number" && width >= 90 && <span>{title}</span>}
        </div>
      )}
    </div>
  );
}

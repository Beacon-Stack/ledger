import { Link, useParams } from "react-router-dom";
import { ArrowLeft } from "lucide-react";
import { timeAgo } from "@/lib/utils";
import { usePeople } from "@/api/plays";
import StatsView, { Avatar } from "@/components/StatsView";

export default function PersonPage() {
  const { id = "" } = useParams();
  const people = usePeople();
  const person = people.data?.people.find((p) => p.id === id);

  return (
    <div style={{ padding: 24, maxWidth: 1280 }}>
      <Link to="/" className="tk-link" style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 13, color: "var(--color-text-secondary)" }}>
        <ArrowLeft size={14} aria-hidden /> <span className="tk-link-title">Dashboard</span>
      </Link>

      {people.data && !person ? (
        <p style={{ fontSize: 13, color: "var(--color-text-secondary)", marginTop: 16 }}>Nobody on record with that id.</p>
      ) : (
        <>
          <div style={{ display: "flex", alignItems: "center", gap: 16, margin: "16px 0 24px" }}>
            <Avatar name={person?.name ?? "?"} size={56} />
            <div>
              <h1 style={{ margin: 0, fontSize: 24, fontWeight: 650, letterSpacing: "-0.01em" }}>{person?.name ?? "…"}</h1>
              <div style={{ fontSize: 13, color: "var(--color-text-secondary)", marginTop: 2 }}>
                {person?.last_watched_at ? `Last watched something ${timeAgo(person.last_watched_at)}` : ""}
                {person && (
                  <>
                    {" · "}
                    <Link to={`/history?person=${person.id}`} style={{ color: "var(--color-accent)" }}>
                      All {person.plays} plays
                    </Link>
                  </>
                )}
              </div>
            </div>
          </div>
          <StatsView personId={id} />
        </>
      )}
    </div>
  );
}

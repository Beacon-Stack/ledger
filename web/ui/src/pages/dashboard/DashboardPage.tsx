import { Link } from "react-router-dom";
import PageHeader from "@beacon-shared/PageHeader";
import { card } from "@/lib/styles";
import { useServer } from "@/api/plays";
import NowPlaying from "@/components/NowPlaying";
import StatsView from "@/components/StatsView";

export default function DashboardPage() {
  const server = useServer();
  return (
    <div style={{ padding: 24, maxWidth: 1280 }}>
      <PageHeader title="Dashboard" description="What is playing, what was watched, and by whom." />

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

      <div style={{ display: "flex", flexDirection: "column", gap: 20 }}>
        <NowPlaying />
        <StatsView />
      </div>
    </div>
  );
}

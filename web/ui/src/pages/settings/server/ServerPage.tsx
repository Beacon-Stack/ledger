import { useEffect, useState } from "react";
import { toast } from "sonner";
import PageHeader from "@beacon-shared/PageHeader";
import { card, sectionHeader } from "@/lib/styles";
import { formatDate, timeAgo } from "@/lib/utils";
import { useReadHistory, useSaveServer, useServer, type MediaServer } from "@/api/plays";

const input: React.CSSProperties = {
  width: "100%",
  height: 34,
  padding: "0 10px",
  fontSize: 13,
  borderRadius: 6,
  border: "1px solid var(--color-border-default)",
  background: "var(--color-bg-elevated)",
  color: "var(--color-text-primary)",
  boxSizing: "border-box",
};

const label: React.CSSProperties = {
  display: "block",
  fontSize: 13,
  fontWeight: 500,
  color: "var(--color-text-primary)",
  marginBottom: 6,
};

const hint: React.CSSProperties = { margin: "6px 0 0", fontSize: 12, lineHeight: 1.5, color: "var(--color-text-muted)" };

const button: React.CSSProperties = {
  padding: "7px 14px",
  fontSize: 13,
  fontWeight: 500,
  borderRadius: 6,
  border: "1px solid var(--color-border-default)",
  background: "var(--color-bg-elevated)",
  color: "var(--color-text-primary)",
  cursor: "pointer",
};

const primary: React.CSSProperties = {
  ...button,
  border: "1px solid var(--color-accent)",
  background: "var(--color-accent)",
  color: "var(--color-accent-fg)",
};

/** One line saying how the last read of the history went. */
export function readSummary(s: MediaServer): { ok: boolean; text: string } {
  if (!s.last_read_at) return { ok: true, text: "The history has not been read yet. It is read a moment after you connect." };
  const when = `${formatDate(s.last_read_at, true)} (${timeAgo(s.last_read_at)})`;
  if (!s.last_read_ok) return { ok: false, text: `The last read, ${when}, failed: ${s.last_error || "unknown error"}` };
  return { ok: true, text: `Last read ${when}.` };
}

export default function ServerPage() {
  const server = useServer();
  const save = useSaveServer();
  const read = useReadHistory();
  const [url, setUrl] = useState("");
  const [token, setToken] = useState("");

  // Fill the address once from what is saved; later refreshes must not
  // overwrite what the person is typing.
  const savedUrl = server.data?.url;
  useEffect(() => {
    if (savedUrl) setUrl((cur) => cur || savedUrl);
  }, [savedUrl]);

  const configured = server.data?.configured ?? false;

  function submit(e: React.FormEvent) {
    e.preventDefault();
    save.mutate(
      { url, token },
      {
        onSuccess: (s) => {
          setToken("");
          setUrl(s.url);
          toast.success(`Connected to ${s.name || "the server"}. Reading its history now.`);
        },
      },
    );
  }

  return (
    <div style={{ padding: 24, maxWidth: 700 }}>
      <PageHeader title="Media Server" description="The Plex server Tracker reads the play history from." />

      {server.error && (
        <div role="alert" style={{ ...card, color: "var(--color-danger)", fontSize: 13, marginBottom: 16 }}>
          Could not load the media server: {server.error.message}
        </div>
      )}

      <form onSubmit={submit} style={{ ...card, marginBottom: 16 }}>
        <p style={sectionHeader}>Connection</p>

        <div style={{ marginBottom: 16 }}>
          <label htmlFor="server-url" style={label}>
            Address
          </label>
          <input
            id="server-url"
            style={input}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="http://192.168.1.10:32400"
            autoComplete="off"
            spellCheck={false}
            required
          />
          <p style={hint}>The address of the server itself. Pasting the address from your browser while Plex is open works too.</p>
        </div>

        <div style={{ marginBottom: 16 }}>
          <label htmlFor="server-token" style={label}>
            Token
          </label>
          <input
            id="server-token"
            type="password"
            style={input}
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder={configured ? "Saved. Leave empty to keep it." : ""}
            autoComplete="off"
            required={!configured}
          />
          <p style={hint}>
            The server's X-Plex-Token. It must belong to the server's owner: Plex only shows the play history to them. It is
            stored on this machine and never shown again.
          </p>
        </div>

        {save.error && (
          <p role="alert" style={{ margin: "0 0 12px", fontSize: 13, color: "var(--color-danger)" }}>
            {save.error.message}
          </p>
        )}

        <button type="submit" style={{ ...primary, opacity: save.isPending ? 0.6 : 1 }} disabled={save.isPending}>
          {save.isPending ? "Checking…" : configured ? "Save" : "Connect"}
        </button>
      </form>

      {server.data?.configured && (
        <section style={card} aria-labelledby="server-history">
          <p id="server-history" style={sectionHeader}>
            History
          </p>
          {(() => {
            const s = readSummary(server.data);
            return (
              <p
                role={s.ok ? undefined : "alert"}
                style={{ margin: 0, fontSize: 13, color: s.ok ? "var(--color-text-secondary)" : "var(--color-danger)" }}
              >
                {s.text}
              </p>
            );
          })()}
          <p style={hint}>
            Connected to {server.data.name || server.data.url}. New plays are picked up every five minutes, and the whole
            history is read again once a day.
          </p>
          <button
            type="button"
            style={{ ...button, marginTop: 12, opacity: read.isPending ? 0.6 : 1 }}
            disabled={read.isPending}
            onClick={() =>
              read.mutate(undefined, {
                onSuccess: () => toast.success("Reading the whole history."),
                onError: (err) => toast.error(err.message),
              })
            }
          >
            Read the whole history now
          </button>
        </section>
      )}
    </div>
  );
}

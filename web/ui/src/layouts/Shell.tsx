import { useEffect, useState } from "react";
import { FileText, History, LayoutDashboard, LogOut, MonitorPlay, Server, ShieldCheck } from "lucide-react";
import Shell, { type NavItem } from "@beacon-shared/Shell";
import { applyTheme } from "@/theme";
import { getAuthStatus, logout } from "@/lib/auth";

const mainNav: NavItem[] = [
  { to: "/", icon: LayoutDashboard, label: "Dashboard" },
  { to: "/history", icon: History, label: "History" },
];

const settingsNav: NavItem[] = [
  { to: "/settings/server", icon: MonitorPlay, label: "Media Server" },
  { to: "/settings/security", icon: ShieldCheck, label: "Security" },
  { to: "/settings/system", icon: Server, label: "System" },
  { to: "/settings/system/logs", icon: FileText, label: "Logs" },
];

// A play triangle.
function AppIcon() {
  return (
    <div
      aria-hidden
      style={{
        width: 32,
        height: 32,
        borderRadius: 8,
        background: "var(--color-accent)",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        flexShrink: 0,
      }}
    >
      <svg width="14" height="14" viewBox="0 0 14 14" style={{ marginLeft: 2 }}>
        <path d="M2 1.5v11l10-5.5z" fill="var(--color-accent-fg)" />
      </svg>
    </div>
  );
}

// Only a login session can be logged out of. On the local network there
// is nothing to log out of, so the button stays hidden.
function LogoutButton() {
  const [hasSession, setHasSession] = useState(false);
  useEffect(() => {
    getAuthStatus()
      .then((s) => setHasSession(s.method === "session"))
      .catch(() => setHasSession(false));
  }, []);
  if (!hasSession) return null;
  return (
    <button
      type="button"
      onClick={() => void logout()}
      style={{
        display: "flex",
        alignItems: "center",
        gap: 8,
        padding: "0 12px",
        height: 36,
        width: "100%",
        color: "var(--color-text-muted)",
        fontSize: 12,
        background: "none",
        border: "none",
        borderRadius: 6,
        cursor: "pointer",
        textAlign: "left",
      }}
    >
      <LogOut size={16} strokeWidth={1.5} style={{ flexShrink: 0 }} />
      <span>Log out</span>
    </button>
  );
}

export default function TrackerShell() {
  useEffect(() => {
    applyTheme();
  }, []);

  return (
    <Shell
      appName="Tracker"
      appIcon={<AppIcon />}
      mainNav={mainNav}
      settingsNav={settingsNav}
      collapsedStorageKey="tracker-sidebar-collapsed"
      sidebarFooterExtras={<LogoutButton />}
    />
  );
}

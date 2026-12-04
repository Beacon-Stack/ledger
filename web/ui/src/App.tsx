import { BrowserRouter, Routes, Route } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Toaster } from "sonner";
import "./index.css";

import { ConfirmProvider } from "@beacon-shared/ConfirmDialog";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import Shell from "@/layouts/Shell";
import HistoryPage from "@/pages/history/HistoryPage";
import LoginPage from "@/pages/login/LoginPage";
import ServerPage from "@/pages/settings/server/ServerPage";
import SecurityPage from "@/pages/settings/security/SecurityPage";
import SystemPage from "@/pages/settings/system/SystemPage";
import LogsPage from "@/pages/settings/system/Logs";

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
});

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ConfirmProvider>
        <BrowserRouter>
          <ErrorBoundary>
            <Routes>
              <Route path="login" element={<LoginPage />} />
              <Route element={<Shell />}>
                <Route index element={<HistoryPage />} />
                <Route path="settings/server" element={<ServerPage />} />
                <Route path="settings/security" element={<SecurityPage />} />
                <Route path="settings/system" element={<SystemPage />} />
                <Route path="settings/system/logs" element={<LogsPage />} />
              </Route>
            </Routes>
          </ErrorBoundary>
        </BrowserRouter>
      </ConfirmProvider>
      <Toaster
        theme="dark"
        position="bottom-right"
        expand
        toastOptions={{
          style: {
            background: "var(--color-bg-elevated)",
            border: "1px solid var(--color-border-default)",
            color: "var(--color-text-primary)",
          },
        }}
      />
    </QueryClientProvider>
  );
}

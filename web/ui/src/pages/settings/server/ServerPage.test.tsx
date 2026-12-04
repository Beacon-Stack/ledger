import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import ServerPage, { readSummary } from "./ServerPage";
import type { MediaServer } from "@/api/plays";

const none: MediaServer = { configured: false, kind: "plex", name: "", url: "", token_set: false, last_read_ok: false };

const connected: MediaServer = {
  configured: true,
  kind: "plex",
  name: "nas",
  url: "http://192.168.1.6:32400",
  token_set: true,
  last_read_at: "2026-12-01T10:00:00Z",
  last_read_ok: true,
};

interface Call {
  method: string;
  url: string;
  body?: unknown;
}

function renderPage(initial: MediaServer, put?: { status: number; body: unknown }) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
      if (url === "/api/v1/server" && method === "PUT") return json(put?.body ?? connected, put?.status ?? 200);
      if (url === "/api/v1/server/read") return json({ message: "Reading the history." }, 202);
      if (url === "/api/v1/server") return json(initial);
      return json({ title: "Not Found" }, 404);
    }),
  );
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ServerPage />
    </QueryClientProvider>,
  );
  return calls;
}

afterEach(() => vi.unstubAllGlobals());

describe("readSummary", () => {
  it("says what happened on the last read", () => {
    expect(readSummary({ ...connected, last_read_at: undefined }).text).toContain("not been read yet");
    expect(readSummary(connected)).toMatchObject({ ok: true });
    const failed = readSummary({ ...connected, last_read_ok: false, last_error: "plex: /accounts answered 500" });
    expect(failed.ok).toBe(false);
    expect(failed.text).toContain("plex: /accounts answered 500");
  });
});

describe("ServerPage", () => {
  it("connects a server with the address and token entered", async () => {
    const calls = renderPage(none);
    await userEvent.type(await screen.findByLabelText("Address"), "http://192.168.1.6:32400");
    await userEvent.type(screen.getByLabelText("Token"), "secret-token");
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));

    await waitFor(() => expect(calls.some((c) => c.method === "PUT")).toBe(true));
    expect(calls.find((c) => c.method === "PUT")?.body).toEqual({
      url: "http://192.168.1.6:32400",
      token: "secret-token",
    });
    // The token is cleared from the form once saved.
    await waitFor(() => expect(screen.getByLabelText("Token")).toHaveValue(""));
    expect(await screen.findByRole("button", { name: "Read the whole history now" })).toBeInTheDocument();
  });

  it("shows the saved address but never a token, and keeps the token when it is left empty", async () => {
    const calls = renderPage(connected);
    const address = await screen.findByLabelText("Address");
    await waitFor(() => expect(address).toHaveValue("http://192.168.1.6:32400"));
    expect(screen.getByLabelText("Token")).toHaveValue("");
    expect(screen.getByLabelText("Token")).not.toBeRequired();

    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(calls.some((c) => c.method === "PUT")).toBe(true));
    expect(calls.find((c) => c.method === "PUT")?.body).toEqual({ url: "http://192.168.1.6:32400", token: "" });
  });

  it("shows why a connection was refused", async () => {
    renderPage(none, { status: 422, body: { title: "Unprocessable Entity", detail: "the server refused the token" } });
    await userEvent.type(await screen.findByLabelText("Address"), "http://plex:32400");
    await userEvent.type(screen.getByLabelText("Token"), "wrong");
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("the server refused the token");
  });

  it("shows a failed read and lets the whole history be read again", async () => {
    const calls = renderPage({ ...connected, last_read_ok: false, last_error: "plex: /accounts answered 500" });
    expect(await screen.findByRole("alert")).toHaveTextContent("plex: /accounts answered 500");

    await userEvent.click(screen.getByRole("button", { name: "Read the whole history now" }));
    await waitFor(() => expect(calls.some((c) => c.url === "/api/v1/server/read" && c.method === "POST")).toBe(true));
  });
});

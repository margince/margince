// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import {
  type Toast,
  ToastProvider,
  ToastRegion,
  useToast,
} from "./design-system/toast";
import { LocaleProvider } from "./i18n";
import { resetToSignedOut } from "./lib/session";
import { meFixture } from "./testing/mefixture";
// Loaded while the file is collected, so a case never waits on its first compile.
import "./features/sign-in/auth";

afterEach(() => {
  cleanup();
  window.location.hash = "";
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

const reader = meFixture({ roles: ["rep"], allow: { contact: ["read"] } });
const nextReader = { ...reader, user: { ...reader.user, id: "next-user" } };
const REFUSED = "Spring campaign was not added";

/** The app signed in as `reader`, with the toast controls a write there holds. */
async function signedIn() {
  let session: typeof reader | null = reader;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (!url.endsWith("/v1/me"))
        return Response.json({ data: [], page: { has_more: false } });
      return session
        ? Response.json(session)
        : Response.json({ code: "unauthorized" }, { status: 401 });
    }),
  );
  const held: { write?: Toast } = {};
  function Write() {
    const toast = useToast();
    const [atStart] = useState(toast);
    held.write = atStart;
    return null;
  }
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], reader);
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <App />
          <Write />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const show = () =>
    act(() => {
      held.write?.show(REFUSED, { tone: "danger", sticky: true });
    });
  const probeAs = async (next: typeof session) => {
    session = next;
    await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  };
  const signOut = async () => {
    session = null;
    await act(() => resetToSignedOut(client));
  };
  return { show, probeAs, signOut };
}

type SignedIn = Awaited<ReturnType<typeof signedIn>>;

describe("a toast from a session that ended", () => {
  it.each<[string, (app: SignedIn) => Promise<void>]>([
    ["a sign-out", (app) => app.signOut()],
    ["an expired session", (app) => app.probeAs(null)],
    ["another reader's sign-in", (app) => app.probeAs(nextReader)],
  ])(
    "leaves the screen at %s, and a late one never reaches the next reader",
    async (_, end) => {
      const app = await signedIn();
      app.show();
      expect(screen.getByText(REFUSED)).toBeInTheDocument();

      await end(app);
      await waitFor(() => expect(screen.queryByText(REFUSED)).toBeNull());

      app.show();
      expect(screen.queryByText(REFUSED)).toBeNull();
      await app.probeAs(nextReader);
      app.show();
      expect(screen.queryByText(REFUSED)).toBeNull();
    },
  );

  it("stays while the same reader is asked for again", async () => {
    const app = await signedIn();
    app.show();
    await app.probeAs(reader);
    expect(screen.getByText(REFUSED)).toBeInTheDocument();
  });
});

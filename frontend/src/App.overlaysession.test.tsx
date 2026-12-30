// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { useContext, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import type { BulkChangeRequest } from "./components/bulkchange";
import { BulkUndoContext, BulkUndoProvider } from "./components/bulkundo";
import {
  FilePreviewProvider,
  useFilePreview,
} from "./design-system/filepreview";
import {
  type Toast,
  ToastProvider,
  ToastRegion,
  useToast,
} from "./design-system/toast";
import { LocaleProvider } from "./i18n";
import { resetToSignedOut } from "./lib/session";
import { STORAGE_KEYS } from "./lib/storage";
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
const FILE = "acme-contract.pdf";
const CONTACT = "Anna Weber";
const UNDO: BulkChangeRequest = {
  recordType: "contact",
  verb: "add_tag",
  rows: [{ id: "c-1", version: 1, label: CONTACT }],
  tag: { id: "t-1", name: "Champion" },
  openId: "open-1",
  undoOf: "batch-1",
};
const UNDO_PREVIEW = {
  record_type: "contact",
  verb: "add_tag",
  count: 1,
  affected: ["c-1"],
  excluded: [],
  sample: [{ id: "c-1", label: CONTACT, before: {}, after: {} }],
  requires_confirmation: false,
  confirm_token: "tok-1",
};

const asReader = () => Response.json(reader);
const asNextReader = () => Response.json(nextReader);
const refused = () => Response.json({ code: "unauthorized" }, { status: 401 });
const confined = () =>
  Response.json({ code: "mfa_enrolment_required" }, { status: 403 });
const unavailable = () =>
  Response.json({ code: "service_unavailable" }, { status: 503 });

/** The app signed in as `reader`, with the overlay controls its screens hold. */
async function signedIn() {
  let session = asReader;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.endsWith("/undo/preview")) return Response.json(UNDO_PREVIEW);
      if (!url.endsWith("/v1/me"))
        return Response.json({ data: [], page: { has_more: false } });
      return session();
    }),
  );
  const held: {
    write?: Toast;
    preview?: ReturnType<typeof useFilePreview>;
    undo?: React.ContextType<typeof BulkUndoContext>;
  } = {};
  function Screen() {
    const toast = useToast();
    const [atStart] = useState(toast);
    held.write = atStart;
    held.preview = useFilePreview();
    held.undo = useContext(BulkUndoContext);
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
          <FilePreviewProvider>
            <BulkUndoProvider>
              <App />
              <Screen />
            </BulkUndoProvider>
          </FilePreviewProvider>
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const show = () =>
    act(() => {
      held.write?.show(REFUSED, { tone: "danger", sticky: true });
    });
  const openFile = () =>
    act(() =>
      held.preview?.open({
        href: "/v1/files/f-1",
        filename: FILE,
        mediaType: "application/pdf",
      }),
    );
  const openUndo = () => act(() => held.undo?.([UNDO]));
  const probeAs = async (next: typeof session) => {
    session = next;
    await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  };
  const signOut = async () => {
    session = refused;
    await act(() => resetToSignedOut(client));
  };
  return { show, openFile, openUndo, probeAs, signOut };
}

type SignedIn = Awaited<ReturnType<typeof signedIn>>;

const ENDINGS: [string, (app: SignedIn) => Promise<void>][] = [
  ["a sign-out", (app) => app.signOut()],
  ["an expired session", (app) => app.probeAs(refused)],
  ["a refusal that confines the account", (app) => app.probeAs(confined)],
  [
    "a sign-out in another tab, in an outage",
    async (app) => {
      await app.probeAs(unavailable);
      const { name } = STORAGE_KEYS.sessionSeen;
      localStorage.removeItem(name);
      act(() => {
        window.dispatchEvent(
          new StorageEvent("storage", { key: name, newValue: null }),
        );
      });
    },
  ],
  ["another reader's sign-in", (app) => app.probeAs(asNextReader)],
];

describe("a toast from a session that ended", () => {
  it.each(ENDINGS)(
    "leaves the screen at %s, and a late one never reaches the next reader",
    async (_, end) => {
      const app = await signedIn();
      app.show();
      expect(screen.getByText(REFUSED)).toBeInTheDocument();

      await end(app);
      await waitFor(() => expect(screen.queryByText(REFUSED)).toBeNull());

      app.show();
      expect(screen.queryByText(REFUSED)).toBeNull();
      await app.probeAs(asNextReader);
      app.show();
      expect(screen.queryByText(REFUSED)).toBeNull();
    },
  );

  it.each([
    ["the same reader is asked for again", asReader],
    ["/me is out of reach", unavailable],
  ])("stays while %s", async (_, answer) => {
    const app = await signedIn();
    app.show();
    await app.probeAs(answer);
    expect(screen.getByText(REFUSED)).toBeInTheDocument();
  });
});

describe("a dialog from a session that ended", () => {
  const dialog = () => screen.queryByRole("dialog");

  it.each(ENDINGS)("puts the open file away at %s", async (_, end) => {
    const app = await signedIn();
    app.openFile();
    expect(screen.getByRole("dialog", { name: FILE })).toBeInTheDocument();
    await end(app);
    await waitFor(() => expect(dialog()).toBeNull());
  });

  it.each(ENDINGS)("puts a bulk undo away at %s", async (_, end) => {
    const app = await signedIn();
    app.openUndo();
    await screen.findByText(CONTACT);
    await end(app);
    await waitFor(() => expect(dialog()).toBeNull());
  });

  it.each([
    ["the same reader is asked for again", asReader],
    ["/me is out of reach", unavailable],
  ])("stays while %s", async (_, answer) => {
    const app = await signedIn();
    app.openFile();
    await app.probeAs(answer);
    expect(screen.getByRole("dialog", { name: FILE })).toBeInTheDocument();
  });
});

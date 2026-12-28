/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { Fragment, type ReactNode, StrictMode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ACTIVITY, presentation } from "../testing/emailpresentation.fixtures";
import { emailDetailKey } from "./emailmessage";
import { EmailThread } from "./emailthread";
import { SourceEmailPanel } from "./sourceemailpanel";

const NEWER = "01a05500-0000-7000-8000-0000000000a2";
const NEWER_BODY = "Countersigned this morning.";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const newer = presentation({
  id: NEWER,
  body: NEWER_BODY,
  summary: {
    ...presentation().summary,
    activity_id: NEWER,
    occurred_at: "2026-09-02T09:15:00Z",
    preview: "Countersigned.",
  },
});
const opened = presentation({
  thread: { members: [newer.summary], next_cursor: null },
});

const json = (body: unknown, status = 200) =>
  Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    }),
  );
const refused = () => json({ title: "forbidden" }, 403);

/** Answers the reads in the order given, and holds every later one open. */
function answers(...inOrder: (() => Promise<Response>)[]) {
  const read = vi.fn(
    () => inOrder.shift()?.() ?? new Promise<Response>(() => undefined),
  );
  vi.stubGlobal("fetch", read);
  return read;
}

function page() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const tree = (children: ReactNode) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
  return { client, tree };
}

const thread = <EmailThread presentation={opened} formatWhen={(iso) => iso} />;

describe("a message of a thread another surface shows too", () => {
  it("draws its own refusal, never the body the other surface was given", async () => {
    answers(() => json(newer), refused);
    const { tree } = page();
    const both = (second: boolean) =>
      tree(
        <>
          <section aria-label="first">{thread}</section>
          <section aria-label="second">{second && thread}</section>
        </>,
      );
    const { rerender } = render(both(false));
    const first = within(screen.getByRole("region", { name: "first" }));
    const second = within(screen.getByRole("region", { name: "second" }));
    expect(await first.findByText(NEWER_BODY)).toBeTruthy();

    rerender(both(true));
    expect(second.queryByText(NEWER_BODY)).toBeNull();
    expect(await second.findByText(englishCopy["state.failed"])).toBeTruthy();
    expect(second.queryByText(NEWER_BODY)).toBeNull();
    expect(first.getByText(NEWER_BODY)).toBeTruthy();
  });

  it("takes the body away when a fresh read of it is refused", async () => {
    answers(() => json(newer), refused);
    const { client, tree } = page();
    render(tree(thread));
    expect(await screen.findByText(NEWER_BODY)).toBeTruthy();

    await act(() =>
      client.invalidateQueries({ queryKey: emailDetailKey(NEWER) }),
    );
    expect(await screen.findByText(englishCopy["state.failed"])).toBeTruthy();
    expect(screen.queryByText(NEWER_BODY)).toBeNull();
  });
});

describe("how often a thread asks for a message", () => {
  const fold = () =>
    fireEvent.click(
      screen.getAllByRole("button", { name: /Dana Buyer/, expanded: true })[0],
    );
  const unfold = () => fireEvent.click(screen.getByText("Countersigned."));

  it.each([
    ["plain", Fragment],
    ["StrictMode", StrictMode],
  ])("asks once per unfolding (%s)", async (_, Mode) => {
    const read = answers(
      () => json(newer),
      () => json(newer),
    );
    const { client, tree } = page();
    render(<Mode>{tree(thread)}</Mode>);
    expect(await screen.findByText(NEWER_BODY)).toBeTruthy();
    expect(read).toHaveBeenCalledTimes(1);

    fold();
    await waitFor(() => expect(client.getQueryCache().getAll()).toEqual([]));
    unfold();
    expect(await screen.findByText(NEWER_BODY)).toBeTruthy();
    expect(read).toHaveBeenCalledTimes(2);
  });
});

describe("two source panels for one message", () => {
  it("each wait for their own answer", async () => {
    const read = answers(() => json(presentation()));
    const { tree } = page();
    const panel = (
      <SourceEmailPanel activityId={ACTIVITY} formatWhen={(iso) => iso} />
    );
    const both = (second: boolean) =>
      tree(
        <>
          <section aria-label="first">{panel}</section>
          <section aria-label="second">{second && panel}</section>
        </>,
      );
    const { rerender } = render(both(false));
    expect(await screen.findByText("Attached, as agreed.")).toBeTruthy();
    rerender(both(true));
    const second = within(screen.getByRole("region", { name: "second" }));
    expect(second.queryByText("Attached, as agreed.")).toBeNull();
    expect(read).toHaveBeenCalledTimes(2);
  });
});

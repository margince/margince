// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { FocusCard, type FocusStep } from "../design-system/focuscard";
import { wholeEnd } from "../design-system/voiceend";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import type { EntityKind } from "../lib/entity";
import { OpenSourceProvider } from "../lib/opensource";
import { forgetSeat } from "../lib/storage";
import { type GrantSpec, meFixture } from "../testing/mefixture";
import {
  type JustIn,
  JustInScope,
  LatestInboundLine,
  useJustInStep,
  useLastExchange,
  useLatestInbound,
} from "./latestinbound";

type Activity = components["schemas"]["Activity"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  forgetSeat();
});

const AT = "2026-10-27T09:00:00Z";

function activity(id: string, fields: Partial<Activity>): Activity {
  return {
    id,
    kind: "email",
    occurred_at: AT,
    occurred_precision: "instant",
    source: "email",
    captured_by: "connector:email",
    created_at: AT,
    updated_at: AT,
    offers_email: true,
    email_target: { entity_type: "contact", entity_id: "p-1" },
    is_done: false,
    ...fields,
  };
}

const MAIL = activity("mail", {
  direction: "inbound",
  subject: "Re: Pricing for 40 seats",
  email_summary: {
    activity_id: "mail",
    occurred_at: AT,
    occurred_precision: "instant",
    display_status: "workspace",
    attachment_count: 0,
    move: "needs_reply",
    version: 1,
    subject: "Re: Pricing for 40 seats",
    preview: "Can you send the order form today?",
    counterparty: "Jonas Weber",
  },
});

const MAIL_IN: JustIn = {
  activity: MAIL,
  kind: "email",
  accepts_request: true,
};

function withProviders(node: ReactNode, openSource = vi.fn()) {
  return render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <OpenSourceProvider openSource={openSource}>{node}</OpenSourceProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function scoped(
  latest: JustIn | undefined,
  card: ReactNode,
  contact?: { attachable?: boolean },
) {
  return (
    <JustInScope
      latest={latest}
      entityType="contact"
      entityId="contact-1"
      contact={contact}
      actions={(row) => <button type="button">Reply to {row.id}</button>}
    >
      {card}
    </JustInScope>
  );
}

const ACTIVE = {
  word: "Active",
  tone: "neutral",
} as const;

const PILOT: FocusStep = {
  key: "pilot",
  kind: "task",
  title: "Send the pilot results",
  sub: "Due 30 Oct",
};

// The item as a record's Focus card takes it: one candidate beside the page's
// own steps. It is left out where the step in hand already cites it.
function Card({
  steps = [],
  about,
  statement,
}: Readonly<{
  steps?: readonly FocusStep[];
  about?: readonly string[];
  statement?: string;
}>) {
  const inbound = useJustInStep(about);
  return (
    <FocusCard
      status={ACTIVE}
      steps={inbound ? [...steps, inbound] : steps}
      statement={statement}
    />
  );
}

const slot = () => document.querySelector(".focus-card-move");

describe("what just came in, as a step on the Focus card", () => {
  it("adds no step outside a record page", () => {
    withProviders(<Card />);
    expect(screen.getByText(englishCopy["standing.next.none"])).toBeTruthy();
  });

  it("adds no step when nothing came in", () => {
    withProviders(scoped(undefined, <Card steps={[PILOT]} />));
    expect(slot()?.textContent).toContain(wholeEnd("Send the pilot results"));
    expect(screen.queryByText("New email")).toBeNull();
  });

  it("takes the slot from a task that is not due", () => {
    withProviders(
      scoped({ ...MAIL_IN, notice: vi.fn() }, <Card steps={[PILOT]} />),
    );
    expect(slot()?.textContent).toContain("Re: Pricing for 40 seats");
    expect(screen.getByText("New email")).toBeTruthy();
    expect(screen.getByText("Can you send the order form today?")).toBeTruthy();
    expect(screen.getByText(/Jonas Weber/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Reply to mail" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Create task" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Noticed" })).toBeTruthy();
    expect(screen.getByText("+1 more")).toBeTruthy();
  });

  it("waits behind a step that is due", () => {
    withProviders(
      scoped(MAIL_IN, <Card steps={[{ ...PILOT, kind: "urgent" }]} />),
    );
    expect(slot()?.textContent).toContain(wholeEnd("Send the pilot results"));
    expect(screen.getByText("+1 more")).toBeTruthy();
  });

  it("stays out where the step in hand already cites it", () => {
    withProviders(scoped(MAIL_IN, <Card steps={[PILOT]} about={["mail"]} />));
    expect(slot()?.textContent).toContain(wholeEnd("Send the pilot results"));
    expect(screen.queryByText("Re: Pricing for 40 seats")).toBeNull();
  });

  it("opens the item", async () => {
    const user = userEvent.setup();
    const openSource = vi.fn();
    withProviders(scoped(MAIL_IN, <Card />), openSource);
    await user.click(screen.getByRole("button", { name: "Read email" }));
    expect(openSource).toHaveBeenCalledWith("mail");
  });

  // Noticed sets the item aside on this browser and writes no record.
  it("keeps Read and Noticed for a reader who may take no verb", () => {
    withProviders(
      scoped(
        { ...MAIL_IN, notice: vi.fn() },
        <Card statement="You can view this contact but not change it." />,
      ),
    );
    expect(
      screen.getByText("You can view this contact but not change it."),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Reply to mail" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Create task" })).toBeNull();
    expect(screen.getByRole("button", { name: "Read email" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Noticed" })).toBeTruthy();
  });

  it("shows a withheld message as what it is, with nothing to open or take on", () => {
    withProviders(
      scoped(
        { ...MAIL_IN, activity: { ...MAIL, content_state: "withheld" } },
        <Card />,
      ),
    );
    expect(screen.getAllByText("New email").length).toBeGreaterThan(0);
    expect(screen.queryByText("Re: Pricing for 40 seats")).toBeNull();
    expect(screen.queryByRole("button", { name: "Read email" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Create task" })).toBeNull();
  });

  it("reads a website form's answers as one line", () => {
    const form = activity("form", {
      kind: "note",
      source: "web_form",
      subject: "Website form: Request a demo",
      body: "We run 45 field reps.\n\nTeam size: 40-60",
    });
    withProviders(
      scoped(
        { activity: form, kind: "web_form", accepts_request: false },
        <Card />,
      ),
    );
    expect(screen.getByText(englishCopy["latest.kind.webForm"])).toBeTruthy();
    expect(
      screen.getByText("We run 45 field reps. · Team size: 40-60"),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Read form" })).toBeTruthy();
  });

  it("reads a website form's note as text, without its markdown", () => {
    const form = activity("form", {
      kind: "note",
      source: "web_form",
      body: "> Hello,\n> we need a quote for 40 seats.\n>\n> **not bold** & more\n>\n> Name: Pat",
    });
    withProviders(
      scoped(
        { activity: form, kind: "web_form", accepts_request: false },
        <Card />,
      ),
    );
    expect(
      screen.getByText(
        "Hello, · we need a quote for 40 seats. · not bold & more · Name: Pat",
      ),
    ).toBeTruthy();
  });

  it("keeps a chat message's own characters, which are not markdown", () => {
    const chat = activity("chat", {
      kind: "message",
      body: "> 10 units\nby Friday",
    });
    withProviders(
      scoped(
        { activity: chat, kind: "message", accepts_request: false },
        <Card />,
      ),
    );
    expect(screen.getByText("> 10 units · by Friday")).toBeTruthy();
  });
});

function serveTasks(allow: GrantSpec = { activity: ["read", "create"] }) {
  const posted: Record<string, unknown>[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : undefined;
      const url = request ? request.url : String(input);
      if (url.endsWith("/me")) {
        return new Response(JSON.stringify(meFixture({ allow })), {
          headers: { "Content-Type": "application/json" },
        });
      }
      const body = request ? await request.text() : String(init?.body ?? "");
      posted.push(JSON.parse(body));
      return new Response(JSON.stringify(activity("task", { kind: "task" })), {
        status: 201,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return posted;
}

describe("making the item a task", () => {
  it("accepts the request, so completing the task settles it", async () => {
    const user = userEvent.setup();
    const posted = serveTasks();
    withProviders(scoped(MAIL_IN, <Card />));
    await user.click(screen.getByRole("button", { name: "Create task" }));
    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toEqual({
      subject: "Reply: Re: Pricing for 40 seats",
      source: "manual",
      request_activity_id: "mail",
    });
  });

  it("makes a task from anything that is no request", async () => {
    const user = userEvent.setup();
    const posted = serveTasks();
    const form = activity("form", {
      kind: "note",
      source: "web_form",
      subject: "Website form: Request a demo",
    });
    withProviders(
      scoped(
        { activity: form, kind: "web_form", accepts_request: false },
        <Card />,
      ),
    );
    await user.click(screen.getByRole("button", { name: "Create task" }));
    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toEqual({
      subject: "Follow up: Website form: Request a demo",
      source: "manual",
      source_activity_id: "form",
    });
  });

  it("offers no task to a seat that may not write activities", async () => {
    const posted = serveTasks({ activity: ["read"] });
    withProviders(scoped(MAIL_IN, <Card />));

    // Drawn while the grants are unknown, gone once /me refuses the write.
    await screen.findByRole("button", { name: "Create task" });
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Create task" })).toBeNull(),
    );
    expect(posted).toHaveLength(0);
  });

  // The task files under the contact the item came in on.
  it.each([
    [true, 1],
    [false, 0],
  ] as const)(
    "on a contact whose attach right is %s, offers %i Create task",
    async (attachable, count) => {
      serveTasks();
      withProviders(scoped(MAIL_IN, <Card />, { attachable }));

      await waitFor(() =>
        expect(
          screen.queryAllByRole("button", { name: "Create task" }),
        ).toHaveLength(count),
      );
    },
  );
});

describe("the Just in line in the record's head", () => {
  it("takes the reader back to the Overview", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    withProviders(<LatestInboundLine latest={MAIL_IN} onOpen={onOpen} />);
    await user.click(
      screen.getByRole("button", {
        name: "New email: open in Overview",
      }),
    );
    expect(onOpen).toHaveBeenCalledOnce();
  });
});

function Probe({ kind, id }: Readonly<{ kind: EntityKind; id: string }>) {
  const latest = useLatestInbound(kind, id);
  return (
    <>
      <span>{latest ? `${latest.kind}:${latest.activity.id}` : "none"}</span>
      {latest?.notice && (
        <button type="button" onClick={latest.notice}>
          Noticed
        </button>
      )}
    </>
  );
}

function serveLatest(
  items: JustIn[],
  lastExchange?: components["schemas"]["LastExchange"],
) {
  const asked: URL[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      asked.push(
        new URL(
          input instanceof Request ? input.url : String(input),
          "https://test.local",
        ),
      );
      const list = { data: items, last_exchange: lastExchange };
      return new Response(JSON.stringify(list), {
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return asked;
}

describe("reading the latest inbound item", () => {
  const chat: JustIn = {
    activity: activity("chat", { kind: "message", direction: "inbound" }),
    kind: "message",
    accepts_request: false,
  };

  it("retries the shared latest item after a capacity timeout", async () => {
    const get = vi
      .fn()
      .mockResolvedValueOnce(
        Response.json(
          { code: "request_timed_out", status: 503 },
          { status: 503 },
        ),
      )
      .mockResolvedValueOnce(Response.json({ data: [MAIL_IN] }));
    vi.stubGlobal("fetch", get);
    withProviders(scoped(undefined, <Probe kind="contact" id="contact-1" />));
    await userEvent.click(
      await screen.findByRole("button", { name: englishCopy["common.retry"] }),
    );
    expect(await screen.findByText("email:mail")).toBeTruthy();
    expect(get).toHaveBeenCalledTimes(2);
  });

  it("asks the server once for the record, and leads with its newest item", async () => {
    const asked = serveLatest([MAIL_IN, chat]);
    withProviders(<Probe kind="lead" id="lead-1" />);
    expect(await screen.findByText("email:mail")).toBeTruthy();
    expect(asked).toHaveLength(1);
    expect(asked[0].pathname).toMatch(/\/activities\/latest-inbound$/);
    expect(asked[0].searchParams.get("entity_type")).toBe("lead");
    expect(asked[0].searchParams.get("entity_id")).toBe("lead-1");
  });

  it("shows nothing once the newest item is noticed, not an older one", async () => {
    const user = userEvent.setup();
    const asked = serveLatest([MAIL_IN, chat]);
    withProviders(<Probe kind="contact" id="contact-noticed" />);
    expect(await screen.findByText("email:mail")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Noticed" }));
    expect(screen.getByText("none")).toBeTruthy();
    cleanup();
    withProviders(<Probe kind="contact" id="contact-noticed" />);
    await waitFor(() => expect(asked).toHaveLength(2));
    expect(screen.getByText("none")).toBeTruthy();
  });
});

// The record's last call, meeting, mail or message as a Focus card's evidence.
function Exchange() {
  const evidence = useLastExchange("contact", "contact-1");
  return <FocusCard status={ACTIVE} evidence={evidence} />;
}

describe("the last exchange as evidence", () => {
  const sent = activity("sent", {
    direction: "outbound",
    subject: "The order form",
  });

  it("says what it was, that it waits on them, and opens it", async () => {
    const user = userEvent.setup();
    const openSource = vi.fn();
    serveLatest([], { activity: sent, whose_move: "them" });
    withProviders(<Exchange />, openSource);
    expect(
      await screen.findByText(/^Last email ·.*· Waiting on them$/),
    ).toBeTruthy();
    expect(screen.getByText("The order form")).toBeTruthy();
    const open = screen.getByRole("button", { name: /^Last email ·/ });
    act(() => open.focus());
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      englishCopy["standing.exchange.view.email"],
    );
    await user.click(open);
    expect(openSource).toHaveBeenCalledWith("sent");
  });

  it("says it is the reader's turn when they spoke last", async () => {
    const call = activity("call", { kind: "call", direction: "inbound" });
    serveLatest([], { activity: call, whose_move: "us" });
    withProviders(<Exchange />);
    expect(
      await screen.findByText(/^Last call ·.*· Your turn to answer$/),
    ).toBeTruthy();
  });

  // A held meeting with no reply direction leaves "neither" move. That is no
  // evidence that nothing is left to do, so the line claims nothing from it.
  it("shows a past meeting and claims nothing from it", async () => {
    const lunch = activity("lunch", {
      kind: "meeting",
      subject: "Introductory lunch",
    });
    serveLatest([], { activity: lunch, whose_move: "neither" });
    withProviders(<Exchange />);
    const line = await screen.findByText(/^Last meeting ·/);
    expect(line.textContent).not.toMatch(/Waiting|turn/);
    expect(screen.getByText("Introductory lunch")).toBeTruthy();
    act(() => screen.getByRole("button", { name: /^Last meeting ·/ }).focus());
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      englishCopy["standing.exchange.view.meeting"],
    );
  });

  it("draws no evidence for a record with no exchange", async () => {
    const asked = serveLatest([]);
    withProviders(<Exchange />);
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(document.querySelector(".focus-card-evidence")).toBeNull();
  });
});

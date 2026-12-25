// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  messageText,
  writeMessage,
} from "../../design-system/richtext-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { REWRITE_ROUTE, rewrittenBody } from "../../testing/compose.testkit";
import { draftButton } from "../../testing/composedraft.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

// Drafting to a CONTACT, from the contact's own page.
//
// The record in the path is the recipient, so the request carries nothing but
// optional steering — the shape /contacts/{id}/draft-email has described since it
// shipped, answered by the same writer as the account and lead paths.
//
// The composer never called it. "Write email" on a contact fell through to the
// company guard, and the rep was told "the model is not configured" — a
// claim about the deployment, made by a browser that had sent no request, on a
// stack whose model was answering transcript readings on the same screen. So
// these assert the ENDPOINT and not merely the words: a test reading the
// sentence alone passes on the tree where this feature does not work.

type Sent = { key: string; body: unknown };

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const PURPOSES = {
  data: [
    {
      id: "p1",
      key: "transactional",
      label: "Deal messages",
      requires_double_opt_in: false,
      created_at: "2026-01-01T00:00:00Z",
    },
  ],
};

const CONTACT_DRAFT = {
  subject: "Zwei Produkte ohne Übersetzung",
  body: "Guten Tag Frau Malherbe,\n\nfür das Beispiel brauchen wir zwei Produkte.",
  generated_by: "model",
  ai_generated: true,
  ai_disclosure: "Drafted with AI assistance. Review before sending.",
};

function stubRoutes(
  overrides: Record<string, () => Response | Promise<Response>> = {},
) {
  const sent: Sent[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      const key = `${method} ${url.pathname.replace(/^\/v1/, "")}`;
      let body: unknown = null;
      if (method !== "GET") {
        try {
          body = request
            ? await request.clone().json()
            : JSON.parse(String(init?.body));
        } catch {
          body = null;
        }
      }
      sent.push({ key, body });
      const override = overrides[key];
      if (override) return override();
      if (key === "GET /consent-purposes") return jsonResponse(PURPOSES);
      if (key === "GET /voice-profiles") return jsonResponse({ data: [] });
      if (isPreviewDoor(url.pathname)) {
        return jsonResponse(allowedPreview(previewedAddresses(body)));
      }
      return jsonResponse({});
    }),
  );
  return sent;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("drafting to a contact", () => {
  it("asks the contact's own endpoint and fills the fields", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    expect(
      await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung"),
    ).toBeTruthy();
    // The endpoint, named. Reaching the ACCOUNT endpoint would ground the
    // message in whatever company sits behind the contact — a conversation the
    // rep never chose — and reaching none is what the page did before.
    expect(
      sent.some((call) => call.key === "POST /contacts/c-1/draft-email"),
    ).toBe(true);
    expect(sent.some((call) => call.key.includes("/companies/"))).toBe(false);
  });

  it("carries the reader's own steering and nothing else", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    draftButton();
    await user.type(
      screen.getByPlaceholderText(/Purpose of the email|Purpose of the reply/),
      "kurz halten",
    );
    await user.click(draftButton());
    await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung");

    const call = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    // The intent, and no recipient among them: the contact in the path IS the
    // recipient, so naming one would be this client answering a question the
    // route does not ask.
    expect(call?.body).toEqual({ intent: "kurz halten" });
  });

  // A rewrite verb has to carry the draft it is a rewrite OF. Without it the
  // server generates a second grounded draft from the same record and the
  // composer swaps it in over the first: a different email rather than a
  // shorter one, and whatever the rep had edited is gone with it.
  it("sends the draft on screen when the reader asks for a rewrite", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
      [REWRITE_ROUTE]: () => rewrittenBody("Kürzer.", "de"),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());
    await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung");

    await user.click(screen.getByRole("button", { name: "Shorter" }));

    await waitFor(() =>
      expect(sent.some((c) => c.key === REWRITE_ROUTE)).toBe(true),
    );
    expect(sent.find((c) => c.key === REWRITE_ROUTE)?.body).toMatchObject({
      envelope: "email",
      verb: "shorter",
      body: CONTACT_DRAFT.body,
      about: { entity_type: "contact", entity_id: "c-1" },
    });
  });

  // The other direction, so `rewrite_of` cannot simply be sent always: a FIRST
  // draft has nothing to rewrite, and a body sent with one would ask the model
  // to revise an empty composer.
  it("sends nothing to rewrite on a first draft", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());
    await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung");

    const first = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    expect(first?.body).toEqual({ intent: "Follow up on our discussion" });
  });

  // Words the rep typed before any draft are what the model revises.
  it("revises the body the reader wrote", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Make this nicer"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );
    writeMessage("Body", "hi, two products missing. pls send");

    await user.click(draftButton());

    await waitFor(() =>
      expect(messageText("Body")).toContain("Guten Tag Frau Malherbe"),
    );
    const ask = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    expect(ask?.body).toEqual({
      intent: "Make this nicer",
      rewrite_of: "hi, two products missing. pls send",
    });
    expect(screen.queryByText(englishCopy["compose.draftKept"])).toBeNull();
  });

  // A revision answers the words that were sent. Words typed while it was out
  // are newer than both, and a silent overwrite would lose them.
  it("keeps words typed while the revision was out, and says so", async () => {
    const user = userEvent.setup();
    let answer: ((response: Response) => void) | undefined;
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    render(
      <ComposeWindow
        intent="Make this nicer"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );
    writeMessage("Body", "hi, two products missing.");

    await user.click(draftButton());
    await waitFor(() => expect(answer).toBeTypeOf("function"));
    writeMessage("Body", "hi, two products missing. And a third.");
    answer?.(jsonResponse(CONTACT_DRAFT));

    expect(
      await screen.findByText(englishCopy["compose.draftKept"]),
    ).toBeTruthy();
    expect(messageText("Body")).toBe("hi, two products missing. And a third.");
    const ask = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    expect(ask?.body).toMatchObject({
      rewrite_of: "hi, two products missing.",
    });
  });

  // The deterministic floor writes from the record and never reads the body.
  // Its answer must not take the place of the words the rep wrote.
  it("keeps the body the reader wrote when no model answered", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /contacts/c-1/draft-email": () =>
        jsonResponse({
          ...CONTACT_DRAFT,
          generated_by: "deterministic",
          ai_generated: false,
          ai_disclosure: null,
        }),
    });
    render(
      <ComposeWindow
        intent="Make this nicer"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );
    writeMessage("Body", "hi, two products missing. pls send");

    await user.click(draftButton());

    await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung");
    expect(messageText("Body")).toContain("pls send");
    expect(screen.getByText(englishCopy["compose.draftKept"])).toBeTruthy();
  });

  // A body past the contract's cap cannot be sent to revise. The route still
  // writes a first draft, and the words on screen stay.
  it("keeps a body too long to revise and asks for a first draft", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Make this nicer"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );
    const long = "a".repeat(20_001);
    writeMessage("Body", long);

    await user.click(draftButton());

    expect(
      await screen.findByText(englishCopy["compose.draftKept"]),
    ).toBeTruthy();
    expect(messageText("Body")).toBe(long);
    const ask = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    expect(ask?.body).toEqual({ intent: "Make this nicer" });
  });

  it("discloses a model-written draft", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(CONTACT_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    expect(
      await screen.findByRole("heading", {
        name: englishCopy["compose.aiDisclosureTitle"],
      }),
    ).toBeTruthy();
  });

  // The sentence a deployment with no model earns, and the one this page used
  // to say without asking anybody.
  it("says the model is unconfigured only when the server says so", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse({}, 501),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["compose.draftUnavailable"]),
      ).toBeTruthy(),
    );
    expect(
      sent.some((call) => call.key === "POST /contacts/c-1/draft-email"),
    ).toBe(true);
  });

  // An origin with no route does not blame the deployment either. A project
  // has no draft-email endpoint to reach.
  it("blames no model and draws no note for an origin with no route", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes();
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="project"
        entityId="pr-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    // No claim about the model, because nothing was asked of it, and no
    // paragraph about the page: the composer stays open for manual writing.
    expect(
      screen.queryByText(englishCopy["compose.draftUnavailable"]),
    ).toBeNull();
    expect(sent.some((call) => call.key.includes("/draft-email"))).toBe(false);
    expect(screen.getByRole("button", { name: "Send" })).toBeTruthy();
  });
});

describe("drafting to everyone a meeting was with", () => {
  it("names the further contacts and opens with all of them in To", async () => {
    const user = userEvent.setup();
    const everyone = [
      "ana@customer.example",
      "ben@customer.example",
      "cleo@customer.example",
    ];
    const sent = stubRoutes({
      "POST /contacts/c-1/draft-email": () =>
        jsonResponse({ ...CONTACT_DRAFT, to: everyone }),
    });
    render(
      <ComposeWindow
        intent="follow up after the meeting"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        followUp={{ alsoTo: ["c-2", "c-3"], aboutActivityId: "m-1" }}
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());
    await screen.findByDisplayValue("Zwei Produkte ohne Übersetzung");

    const call = sent.find((c) => c.key === "POST /contacts/c-1/draft-email");
    expect(call?.body).toMatchObject({
      also_to: ["c-2", "c-3"],
      about_activity_id: "m-1",
    });
    for (const address of everyone) {
      expect(await screen.findByText(address)).toBeTruthy();
    }
  });
});

describe("saying which writer drafted the email", () => {
  const TEMPLATE_DRAFT = {
    subject: "Following up",
    body: "Hi Annabelle,\n\nWould a short call in the next week or two be useful?",
    generated_by: "deterministic",
    ai_generated: false,
    ai_disclosure: null,
    language: "en",
  };

  function draftTo(answer: object) {
    stubRoutes({
      "POST /contacts/c-1/draft-email": () => jsonResponse(answer),
    });
    render(
      <ComposeWindow
        intent="Ask whether they want a demo next Tuesday"
        entityType="contact"
        entityId="c-1"
        contactId="c-1"
        recordAddress="annabelle@akeneo.example"
        open
        onClose={vi.fn()}
      />,
    );
  }

  it("says a template wrote the words and offers no rewrites", async () => {
    const user = userEvent.setup();
    draftTo(TEMPLATE_DRAFT);

    await user.click(draftButton());

    expect(
      await screen.findByText(englishCopy["compose.templateDraftTitle"]),
    ).toBeTruthy();
    expect(screen.getByText(englishCopy["compose.templateDraft"])).toBeTruthy();
    expect(messageText("Body")).toContain("Would a short call");
    // The arrival in violet says a model wrote the words, so a template has none.
    expect(document.querySelector("[data-ai-reveal]")).toBeNull();
    expect(
      screen.queryByText(englishCopy["compose.aiDisclosureTitle"]),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Polish" })).toBeNull();
    expect(
      screen.queryByRole("combobox", {
        name: englishCopy["compose.draftLanguage"],
      }),
    ).toBeNull();
    // The purpose stays, so the reader can ask again.
    expect(
      screen.getByDisplayValue("Ask whether they want a demo next Tuesday"),
    ).toBeTruthy();
    expect(draftButton()).toBeTruthy();
  });

  it("discloses a model's draft and offers its rewrites", async () => {
    const user = userEvent.setup();
    draftTo(CONTACT_DRAFT);

    await user.click(draftButton());

    expect(
      await screen.findByText(englishCopy["compose.aiDisclosureTitle"]),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Polish" })).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["compose.templateDraftTitle"]),
    ).toBeNull();
  });
});

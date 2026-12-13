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
import { draftButton, redraft } from "../../testing/composedraft.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

// Drafting to a LEAD.
//
// A lead is the shape the contact drafter's own contract describes: the record
// IS the recipient, so there is no contact to name and no deal or project to
// pick. Before this the composer refused every record but a company, and
// "Draft with AI" on a lead did nothing at all.
//
// These assert which ENDPOINT the button reaches, because that is the whole
// question: one writer answers all three paths, and a lead reaching the account
// endpoint — or none — is the defect.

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

const LEAD_DRAFT = {
  subject: "Following up on your pricing question",
  body: "Hi Dung,\n\nYou asked what this would cost for 40 seats.",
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

describe("drafting to a lead", () => {
  it("asks the lead's own endpoint and fills the fields", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /leads/l-1/draft-email": () => jsonResponse(LEAD_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    expect(
      await screen.findByDisplayValue("Following up on your pricing question"),
    ).toBeTruthy();
    // The endpoint, named. A lead that reached the ACCOUNT endpoint would be
    // asking the server to ground a message in a company it has no link
    // to, and a lead that reached none would fill nothing at all.
    expect(
      sent.some((call) => call.key === "POST /leads/l-1/draft-email"),
    ).toBe(true);
    expect(sent.some((call) => call.key.includes("/companies/"))).toBe(false);
  });

  it("carries the reader's own steering and nothing else", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /leads/l-1/draft-email": () => jsonResponse(LEAD_DRAFT),
    });
    render(
      <ComposeWindow
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
        open
        onClose={vi.fn()}
      />,
    );

    draftButton();
    await user.type(
      screen.getByPlaceholderText(/Purpose of the email|Purpose of the reply/),
      "shorter",
    );
    await user.click(draftButton());
    await screen.findByDisplayValue("Following up on your pricing question");

    const call = sent.find((c) => c.key === "POST /leads/l-1/draft-email");
    // The intent, and no recipient among them: naming one would be this client
    // deciding who a lead's message goes to, which is the record's own field.
    expect(call?.body).toEqual({ intent: "shorter" });
  });

  it("rewrites the lead draft on screen, and revises a rep's edit when asked again", async () => {
    const user = userEvent.setup();
    const first = { ...LEAD_DRAFT, body: "Hi Dung, what 40 seats cost." };
    const third = { ...LEAD_DRAFT, body: "Hi Dung, short, with your line." };
    const answers = [first, third];
    let call = 0;
    const sent = stubRoutes({
      "POST /leads/l-1/draft-email": () =>
        jsonResponse(answers[Math.min(call++, answers.length - 1)]),
      [REWRITE_ROUTE]: () => rewrittenBody("Hi Dung, short."),
      "PUT /mail-drafts": () => new Response(null, { status: 204 }),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());
    await waitFor(() => expect(messageText("Body")).toBe(first.body));
    await user.click(screen.getByRole("button", { name: "Shorter" }));
    await waitFor(() => expect(messageText("Body")).toBe("Hi Dung, short."));
    expect(sent.find((c) => c.key === REWRITE_ROUTE)?.body).toMatchObject({
      verb: "shorter",
      body: first.body,
      about: { entity_type: "lead", entity_id: "l-1" },
    });

    writeMessage("Body", "Hi Dung, short. My own line.");
    await redraft(user);
    await waitFor(() => expect(messageText("Body")).toBe(third.body));
    const again = sent.filter((c) => c.key === "POST /leads/l-1/draft-email");
    expect(again[1]?.body).toMatchObject({
      rewrite_of: "Hi Dung, short. My own line.",
    });
  });

  it("discloses a model-written draft", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /leads/l-1/draft-email": () => jsonResponse(LEAD_DRAFT),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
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

  it("says a template wrote a lead draft the model could not", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /leads/l-1/draft-email": () =>
        jsonResponse({
          ...LEAD_DRAFT,
          generated_by: "deterministic",
          ai_generated: false,
          ai_disclosure: null,
        }),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(draftButton());

    expect(
      await screen.findByText(englishCopy["compose.templateDraftTitle"]),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Shorter" })).toBeNull();
  });

  // A deployment running no model answers 501, and the composer says so rather
  // than leaving a button that does nothing when pressed.
  //
  // The ENDPOINT is asserted alongside the sentence, because the sentence alone
  // is what the composer said before this branch existed: a lead fell through
  // to "unavailable" without asking anything, so a test reading only the words
  // would pass over a tree where drafting to a lead does not work at all.
  it("says drafting is unavailable when the deployment runs no model", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /leads/l-1/draft-email": () => jsonResponse({}, 501),
    });
    render(
      <ComposeWindow
        intent="Follow up on our discussion"
        entityType="lead"
        entityId="l-1"
        recordAddress="dung.ly@newsky.example"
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
      sent.some((call) => call.key === "POST /leads/l-1/draft-email"),
    ).toBe(true);
  });
});

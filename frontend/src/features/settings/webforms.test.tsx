/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import * as nodeCrypto from "node:crypto";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { CustomField } from "../../components/customfields.form";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  draftFor,
  missingFields,
  narrowedOrigins,
  webFormBodyOf,
} from "./webformdrawer";
import type { WebForm } from "./webformkinds";
import { WebFormsCard } from "./webforms";
import { browserSnippet, intakeUrlOf, serverSnippet } from "./webformsnippet";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const OPERATOR: GrantSpec = { integrations: ["create", "update", "delete"] };

const contactForm: WebForm = {
  id: "wf-1",
  name: "Contact page",
  form_key: "abcdefghijklmnopqrstuvwxyz012345",
  sender: "browser",
  allowed_origins: ["https://www.acme.test"],
  lead_origin: "website",
  owner_id: null,
  field_map: {},
  consent_required: false,
  consent_policy_version: null,
  consent_wording: null,
  redirect_url: null,
  success_message: null,
  state: "active",
  secret_configured: false,
  version: 3,
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
  archived_at: null,
  last_post_at: null,
};

const budgetField: CustomField = {
  id: "cf-1",
  object: "lead",
  label: "Budget",
  slug: "budget",
  type: "number",
  status: "active",
  column_name: "cf_budget",
  show_in_create: true,
  reportable: false,
  created_by: "u1",
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
  version: 1,
};

// The roster an owner picker reads: a colleague, and one outside the reader's
// own scope. A read seat and an agent seat are refused as owners.
const roster = {
  data: [
    {
      id: "u-42",
      display_name: "Jane Doe",
      email: "jane@acme.test",
      is_agent: false,
    },
    {
      id: "u-77",
      display_name: "Sam Field",
      email: "sam@acme.test",
      is_agent: false,
      assignable: false,
      can_own_records: true,
    },
    {
      id: "u-88",
      display_name: "Rita Reader",
      email: "rita@acme.test",
      is_agent: false,
      assignable: false,
      can_own_records: false,
    },
    {
      id: "agent-1",
      display_name: "Runner Bot",
      email: "bot@acme.test",
      is_agent: true,
    },
  ],
  page: { has_more: false },
};

// A colleague who left: named by the names read, absent from the roster.
const departedSeat = {
  id: "u-gone",
  display_name: "Max Former",
  email: "max@acme.test",
  is_agent: false,
  departed: true,
};

type Sent = { method: string; url: string; body: unknown; ifMatch: string };

// The backend the card talks to: the list, plus whatever a case writes. Every
// write is recorded so a case can assert what was sent.
function backendFor(
  allow: GrantSpec,
  forms: readonly (WebForm | Omit<WebForm, "last_post_at">)[],
  writes: Record<string, () => Response> = {},
) {
  const sent: Sent[] = [];
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const req =
      input instanceof Request ? input : new Request(String(input), init);
    if (req.url.endsWith("/v1/me")) {
      return jsonResponse(meFixture({ allow }));
    }
    if (req.method === "GET" && req.url.includes("/v1/web-forms")) {
      return jsonResponse({ data: forms, secrets_available: true });
    }
    if (req.method === "GET" && req.url.includes("/v1/custom-fields")) {
      return jsonResponse({ page: { has_more: false }, data: [budgetField] });
    }
    if (req.method === "GET" && new URL(req.url).pathname === "/v1/users") {
      return jsonResponse(roster);
    }
    if (new URL(req.url).pathname === "/v1/users/names") {
      return jsonResponse({ data: [...roster.data, departedSeat] });
    }
    const route = `${req.method} ${new URL(req.url).pathname}`;
    const answer = writes[route];
    if (!answer) {
      throw new Error(`unexpected request: ${route}`);
    }
    const text = await req.text();
    sent.push({
      method: req.method,
      url: req.url,
      body: text ? JSON.parse(text) : null,
      ifMatch: req.headers.get("If-Match") ?? "",
    });
    return answer();
  });
  return { fetch, sent };
}

const render = (ui: ReactNode) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("WebFormsCard", () => {
  it("lists each form with its state and sender", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, [contactForm]).fetch);
    render(<WebFormsCard />);
    expect(await screen.findByText("Contact page")).toBeTruthy();
    expect(screen.getByText("https://www.acme.test")).toBeTruthy();
    expect(screen.getByText("Active")).toBeTruthy();
    expect(screen.getByText(en["webForms.sender.browser"])).toBeTruthy();
  });

  it("marks a Webflow form that is still waiting for Webflow's secret", async () => {
    const waiting: WebForm = {
      ...contactForm,
      sender: "webflow",
      allowed_origins: [],
      secret_configured: false,
    };
    vi.stubGlobal("fetch", backendFor(OPERATOR, [waiting]).fetch);
    render(<WebFormsCard />);
    expect(
      await screen.findByText(en["webForms.row.secretMissing"]),
    ).toBeTruthy();
  });

  it("names the form in the heading of its Archive dialog", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, [contactForm]).fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(
      await screen.findByRole("button", { name: "Actions for Contact page" }),
    );
    await user.click(await screen.findByTestId("archive-record"));
    expect(
      await screen.findByRole("heading", { name: "Archive Contact page?" }),
    ).toBeTruthy();
  });

  it("offers no write control to a role without the integrations grants", async () => {
    vi.stubGlobal("fetch", backendFor({}, [contactForm]).fetch);
    render(<WebFormsCard />);
    expect(await screen.findByText(/Read-only/)).toBeTruthy();
    expect(screen.queryByTestId("new-web-form")).toBeNull();
    expect(screen.queryByTestId("edit-web-form")).toBeNull();
  });

  it("creates a browser form and shows where to post", async () => {
    const created = { ...contactForm, name: "Demo request" };
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () => jsonResponse(created, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.type(
      screen.getByLabelText(/^Websites/),
      "https://www.acme.test\nhttps://acme.test",
    );
    await user.click(screen.getByTestId("save-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]?.body).toMatchObject({
      name: "Demo request",
      sender: "browser",
      allowed_origins: ["https://www.acme.test", "https://acme.test"],
    });
    const address = await screen.findByTestId("web-form-address");
    expect(address.textContent).toContain(
      `/v1/public/forms/${contactForm.form_key}`,
    );
    expect(screen.getByTestId("web-form-snippet").textContent).toContain(
      'name="_mrg_hp"',
    );
    expect(
      (await screen.findByTestId("web-form-custom-fields")).textContent,
    ).toContain("cf_budget (Budget)");
  });

  it("sends each new lead to the owner picked for the form", async () => {
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () =>
        jsonResponse({ ...contactForm, owner_id: "u-42" }, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.type(screen.getByLabelText(/^Websites/), "https://acme.test");
    await user.click(
      screen.getByRole("button", { name: en["webForms.field.claimantsAdd"] }),
    );
    await screen.findByRole("checkbox", { name: /^Jane Doe/ });
    expect(screen.getByRole("checkbox", { name: /^Sam Field/ })).toBeTruthy();
    expect(screen.queryByRole("checkbox", { name: /^Rita Reader/ })).toBeNull();
    expect(screen.queryByRole("checkbox", { name: /^Runner Bot/ })).toBeNull();
    await user.click(screen.getByRole("checkbox", { name: /^Jane Doe/ }));
    await user.click(screen.getByRole("button", { name: "Done" }));
    await user.click(screen.getByTestId("save-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]?.body).toMatchObject({ owner_id: "u-42" });
  });

  it("names the product each new lead from the form asks about", async () => {
    const backend = backendFor(OPERATOR, [], {
      "GET /v1/products": () =>
        jsonResponse({
          data: [
            {
              id: "p-suite",
              name: "Suite",
              unit: "month",
              unit_price_minor: 9_900,
              currency: "EUR",
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      "POST /v1/web-forms": () =>
        jsonResponse({ ...contactForm, product_id: "p-suite" }, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.type(screen.getByLabelText(/^Websites/), "https://acme.test");
    await user.type(screen.getByLabelText(/^Product/), "Sui");
    await user.click(await screen.findByRole("button", { name: /Suite/ }));
    await user.click(screen.getByTestId("save-web-form"));

    // The product search is a GET the backend records too.
    const posted = () => backend.sent.filter((call) => call.method === "POST");
    await waitFor(() => expect(posted()).toHaveLength(1));
    expect(posted()[0]?.body).toMatchObject({ product_id: "p-suite" });
  });

  it("sends the privacy notice and the policy it links to", async () => {
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () => jsonResponse(contactForm, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.type(screen.getByLabelText(/^Websites/), "https://acme.test");
    await user.type(
      screen.getByLabelText(/^Privacy notice/),
      "We use your details to answer you.",
    );
    await user.type(
      screen.getByLabelText(/^Privacy policy link/),
      "https://acme.test/privacy",
    );
    await user.click(screen.getByTestId("save-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]?.body).toMatchObject({
      privacy_notice: "We use your details to answer you.",
      privacy_notice_url: "https://acme.test/privacy",
    });
  });

  it("names the owner each form's leads go to", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(OPERATOR, [{ ...contactForm, owner_id: "u-42" }]).fetch,
    );
    render(<WebFormsCard />);
    const row = await screen.findByTestId("web-form-wf-1");
    expect(await within(row).findByText("Jane Doe")).toBeTruthy();
    expect(
      screen.getByRole("columnheader", { name: en["webForms.col.owner"] }),
    ).toBeTruthy();
  });

  it("says a form with no owner sends its leads unassigned", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, [contactForm]).fetch);
    render(<WebFormsCard />);
    const row = await screen.findByTestId("web-form-wf-1");
    expect(within(row).getByText("Unassigned")).toBeTruthy();
  });

  it("leaves a handled form's leads to its inquiry handling", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(OPERATOR, [
        { ...contactForm, owner_id: "u-42", handling_automation_id: "au-1" },
      ]).fetch,
    );
    render(<WebFormsCard />);
    const row = await screen.findByTestId("web-form-wf-1");
    expect(within(row).getByText(en["inquiry.handling"])).toBeTruthy();
    expect(within(row).queryByText("Jane Doe")).toBeNull();
  });

  it("opens a form's settings from its row and from its menu", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, [contactForm]).fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("web-form-wf-1"));
    expect(
      await screen.findByRole("heading", {
        name: en["webForms.drawer.editTitle"],
      }),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("heading", {
          name: en["webForms.drawer.editTitle"],
        }),
      ).toBeNull(),
    );
    await user.click(
      screen.getByRole("button", { name: "Actions for Contact page" }),
    );
    await user.click(await screen.findByTestId("edit-web-form"));
    expect(
      await screen.findByRole("heading", {
        name: en["webForms.drawer.editTitle"],
      }),
    ).toBeTruthy();
  });

  it("keeps a reader's rows shut", async () => {
    vi.stubGlobal("fetch", backendFor({}, [contactForm]).fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("web-form-wf-1"));
    expect(
      screen.queryByRole("heading", { name: en["webForms.drawer.editTitle"] }),
    ).toBeNull();
  });

  it("says when each form last landed a post, or that none has yet", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(OPERATOR, [
        { ...contactForm, last_post_at: "2026-10-30T09:00:00Z" },
        { ...contactForm, id: "wf-2", name: "Demo page", last_post_at: null },
      ]).fetch,
    );
    render(<WebFormsCard />);
    const posted = await screen.findByTestId("web-form-wf-1");
    expect(within(posted).getByText(/2026/)).toBeTruthy();
    expect(within(posted).queryByText("None yet")).toBeNull();
    expect(
      within(screen.getByTestId("web-form-wf-2")).getByText("None yet"),
    ).toBeTruthy();
  });

  it("tells the admin when the intake refuses posts, and why", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(OPERATOR, [
        {
          ...contactForm,
          intake: { state: "throttled", since: "2026-10-30T09:02:00Z" },
        },
        {
          ...contactForm,
          id: "wf-2",
          name: "Demo page",
          intake: { state: "blocked", until: "2026-10-30T09:30:00Z" },
        },
        {
          ...contactForm,
          id: "wf-3",
          name: "Event page",
          intake: { state: "paused_all", until: "2026-10-30T09:30:00Z" },
        },
      ]).fetch,
    );
    render(<WebFormsCard />);
    expect(
      await screen.findByText(/^Throttled since .+, too many submissions$/),
    ).toBeTruthy();
    expect(screen.getByText(/^Blocked until /)).toBeTruthy();
    expect(screen.getByText(en["webForms.row.intake.pausedAll"])).toBeTruthy();
  });

  it("says nothing about the intake while it takes posts as usual", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, [contactForm]).fetch);
    render(<WebFormsCard />);
    expect(await screen.findByText("Contact page")).toBeTruthy();
    expect(screen.queryByTestId("web-form-intake")).toBeNull();
  });

  it("says nothing about posts when the server does not report them", async () => {
    const { last_post_at: _, ...fromAnOlderServer } = contactForm;
    vi.stubGlobal("fetch", backendFor(OPERATOR, [fromAnOlderServer]).fetch);
    render(<WebFormsCard />);
    expect(await screen.findByText("Contact page")).toBeTruthy();
    expect(screen.queryByText("None yet")).toBeNull();
  });

  it("says leads arrive unassigned once the form's owner left", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(OPERATOR, [{ ...contactForm, owner_id: "u-gone" }]).fetch,
    );
    const user = userEvent.setup();
    render(<WebFormsCard />);
    expect(
      await screen.findByText(
        "Max Former left, so new leads arrive unassigned",
      ),
    ).toBeTruthy();
    await user.click(screen.getByTestId("web-form-wf-1"));
    expect(await screen.findByText("Max Former (left)")).toBeTruthy();
    expect(
      screen.getByText(en["webForms.field.claimantsAllGone"]),
    ).toBeTruthy();
  });

  it("flags every empty required field on Create and sends nothing", async () => {
    const backend = backendFor(OPERATOR, []);
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.click(screen.getByTestId("save-web-form"));

    expect(screen.getByText(en["webForms.required.name"])).toBeTruthy();
    expect(screen.getByText(en["webForms.required.origins"])).toBeTruthy();
    expect(backend.sent).toHaveLength(0);
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    expect(screen.queryByText(en["webForms.required.name"])).toBeNull();
  });

  it("says a page address is kept as its website", async () => {
    vi.stubGlobal("fetch", backendFor(OPERATOR, []).fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(
      screen.getByLabelText(/^Websites/),
      "https://a.example/path",
    );

    expect(
      screen.getByText(
        "https://a.example/path is kept as https://a.example: every page of that website can post.",
      ),
    ).toBeTruthy();
  });

  it("shows a server form's minted secret once, with the caution", async () => {
    const created = {
      ...contactForm,
      sender: "server",
      allowed_origins: [],
      signing_secret: "mwf_minted",
    };
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () => jsonResponse(created, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.click(screen.getByRole("radio", { name: /Website server/ }));
    await user.click(screen.getByTestId("save-web-form"));

    expect((await screen.findByTestId("web-form-secret")).textContent).toBe(
      "mwf_minted",
    );
    expect(backend.sent[0]?.body).not.toHaveProperty("allowed_origins");
    expect(screen.getByText(/destroys the only copy/)).toBeTruthy();
  });

  it("asks before Escape closes a minted secret nobody copied", async () => {
    const created = {
      ...contactForm,
      sender: "server",
      allowed_origins: [],
      signing_secret: "mwf_minted",
    };
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () => jsonResponse(created, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.type(screen.getByLabelText(/^Name/), "Demo request");
    await user.click(screen.getByRole("radio", { name: /Website server/ }));
    await user.click(screen.getByTestId("save-web-form"));
    await screen.findByTestId("web-form-secret");

    await user.keyboard("{Escape}");
    const question = await screen.findByRole("dialog", {
      name: en["unsaved.title"],
    });
    expect(question.textContent).toContain(en["webForms.setup.leaveWarning"]);
    expect(
      within(question).queryByRole("button", {
        name: en["unsaved.keepEditing"],
      }),
    ).toBeNull();
    await user.click(
      within(question).getByRole("button", { name: en["create.cancel"] }),
    );
    expect(screen.getByTestId("web-form-secret").textContent).toBe(
      "mwf_minted",
    );

    await user.keyboard("{Escape}");
    await user.click(
      await screen.findByRole("button", { name: en["unsaved.discard"] }),
    );
    await waitFor(() =>
      expect(screen.queryByTestId("web-form-secret")).toBeNull(),
    );
  });

  it("sets a Tally form up with no secret to bring, and says where each value goes", async () => {
    const created = {
      ...contactForm,
      sender: "tally",
      allowed_origins: [],
      signing_secret: "mwf_for_tally",
    };
    const backend = backendFor(OPERATOR, [], {
      "POST /v1/web-forms": () => jsonResponse(created, 201),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("new-web-form"));
    await user.click(screen.getByRole("radio", { name: /^Tally/ }));
    await user.type(screen.getByLabelText(/^Name/), "Tally survey");
    expect(screen.queryByLabelText(/^Signing secret/)).toBeNull();
    await user.click(screen.getByTestId("save-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]?.body).toMatchObject({ sender: "tally" });
    expect(backend.sent[0]?.body).not.toHaveProperty("sender_secret");
    expect((await screen.findByTestId("web-form-secret")).textContent).toBe(
      "mwf_for_tally",
    );
    expect(screen.getByText(/In Tally, open the form/)).toBeTruthy();
    expect(
      screen.getByText(/Paste the form secret in Signing secret/),
    ).toBeTruthy();
    expect(screen.queryByTestId("web-form-snippet")).toBeNull();
  });

  it("pauses a form against the version it was read at", async () => {
    const backend = backendFor(OPERATOR, [contactForm], {
      "PATCH /v1/web-forms/wf-1": () =>
        jsonResponse({ ...contactForm, state: "paused", version: 4 }),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(
      await screen.findByRole("button", { name: "Actions for Contact page" }),
    );
    await user.click(await screen.findByTestId("toggle-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]).toMatchObject({
      body: { state: "paused" },
      ifMatch: "3",
    });
  });
});

describe("WebFormsCard actions", () => {
  const serverForm: WebForm = {
    ...contactForm,
    sender: "server",
    allowed_origins: [],
    secret_configured: true,
  };

  it("rotates a server form's secret only after confirming, and shows the new one", async () => {
    const backend = backendFor(OPERATOR, [serverForm], {
      "POST /v1/web-forms/wf-1/rotate-secret": () =>
        jsonResponse({ ...serverForm, signing_secret: "mwf_rotated" }),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(
      await screen.findByRole("button", { name: "Actions for Contact page" }),
    );
    await user.click(await screen.findByTestId("rotate-web-form-secret"));
    expect(backend.sent).toHaveLength(0);
    const confirm = await screen.findAllByRole("button", {
      name: en["webForms.rotate"],
    });
    await user.click(confirm[confirm.length - 1] as HTMLElement);

    expect((await screen.findByTestId("web-form-secret")).textContent).toBe(
      "mwf_rotated",
    );
    expect(backend.sent[0]?.url).toContain("/rotate-secret");
  });

  it("edits a form's consent against the version it was read at", async () => {
    const backend = backendFor(OPERATOR, [contactForm], {
      "PATCH /v1/web-forms/wf-1": () =>
        jsonResponse({ ...contactForm, consent_required: true, version: 4 }),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("web-form-wf-1"));
    await user.click(screen.getByLabelText(/Require consent/));
    await user.type(
      screen.getByLabelText(/^Consent wording/),
      "You may answer me.",
    );
    await user.type(
      screen.getByLabelText(/^Privacy policy version/),
      "2026-10",
    );
    await user.click(screen.getByTestId("save-web-form"));

    await waitFor(() => expect(backend.sent).toHaveLength(1));
    expect(backend.sent[0]).toMatchObject({
      method: "PATCH",
      ifMatch: "3",
      body: {
        consent_required: true,
        consent_wording: "You may answer me.",
        consent_policy_version: "2026-10",
      },
    });
    expect(backend.sent[0]?.body).not.toHaveProperty("sender");
  });

  it("puts a refused setting under its own field until it is corrected", async () => {
    const backend = backendFor(OPERATOR, [contactForm], {
      "PATCH /v1/web-forms/wf-1": () =>
        jsonResponse(
          {
            type: "about:blank",
            title: "Unprocessable",
            status: 422,
            code: "validation_error",
            details: {
              errors: [
                {
                  field: "redirect_url",
                  code: "invalid",
                  message: "must be an https address",
                },
              ],
            },
          },
          422,
        ),
    });
    vi.stubGlobal("fetch", backend.fetch);
    const user = userEvent.setup();
    render(<WebFormsCard />);
    await user.click(await screen.findByTestId("web-form-wf-1"));
    await user.type(screen.getByLabelText(/^Thank-you page/), "x");
    await user.click(screen.getByTestId("save-web-form"));

    expect(await screen.findByText("Must be an https address.")).toBeTruthy();
    await user.type(screen.getByLabelText(/^Thank-you page/), "y");
    expect(screen.queryByText("Must be an https address.")).toBeNull();
  });
});

describe("web form settings", () => {
  it("names each required field a draft leaves empty", () => {
    const empty = draftFor();
    expect([...missingFields(empty).keys()]).toEqual([
      "name",
      "allowed_origins",
    ]);
    const builder = { ...empty, name: "Leads", sender: "typeform" as const };
    expect(missingFields(builder).size).toBe(0);
    const consent = { ...builder, consentRequired: true };
    expect([...missingFields(consent).keys()]).toEqual(["consent_wording"]);
  });

  it("names only the entries saved as another spelling of their website", () => {
    const draft = {
      ...draftFor(),
      origins:
        "https://a.example\nhttps://b.example/\nhttps://c.example/x?y\nhttps://d.example:443\nnot a url",
    };
    expect(narrowedOrigins(draft)).toEqual([
      { entry: "https://c.example/x?y", origin: "https://c.example" },
      { entry: "https://d.example:443", origin: "https://d.example" },
    ]);
  });

  it("sends each website as a post's Origin header spells it", () => {
    const draft = {
      ...draftFor(),
      origins: "https://c.example/x?y\nhttps://d.example:443\nnot-a-url",
    };
    expect(webFormBodyOf(draft).allowed_origins).toEqual([
      "https://c.example",
      "https://d.example",
      "not-a-url",
    ]);
  });

  it("keeps Webflow's stored secret when the field is left empty", () => {
    const builder = { ...contactForm, sender: "webflow" as const };
    expect(webFormBodyOf(draftFor(builder))).not.toHaveProperty(
      "sender_secret",
    );
    expect(
      webFormBodyOf({ ...draftFor(builder), senderSecret: " s3cret " }),
    ).toMatchObject({ sender_secret: "s3cret" });
  });

  it("sends the owner only when it changed, and null to unassign", () => {
    const owned = { ...contactForm, owner_id: "u-42" };
    expect(webFormBodyOf(draftFor(owned), owned)).not.toHaveProperty(
      "owner_id",
    );
    expect(
      webFormBodyOf({ ...draftFor(owned), colleagues: [] }, owned).owner_id,
    ).toBeNull();
    expect(webFormBodyOf(draftFor())).not.toHaveProperty("owner_id");
  });

  it("sends several colleagues as a list, and one of them as the owner", () => {
    const owned = { ...contactForm, owner_id: "u-42" };
    expect(
      webFormBodyOf(
        { ...draftFor(owned), colleagues: ["u-42", "u-77"] },
        owned,
      ),
    ).toMatchObject({ owner_id: null, claimant_ids: ["u-42", "u-77"] });
    const shared = { ...contactForm, claimant_ids: ["u-42", "u-77"] };
    expect(webFormBodyOf(draftFor(shared), shared)).not.toHaveProperty(
      "claimant_ids",
    );
    expect(
      webFormBodyOf({ ...draftFor(shared), colleagues: ["u-77"] }, shared),
    ).toMatchObject({ owner_id: "u-77", claimant_ids: [] });
  });

  it("clears an emptied optional setting instead of storing blank text", () => {
    const body = webFormBodyOf({
      ...draftFor({ ...contactForm, redirect_url: "https://acme.test/x" }),
      redirectUrl: "  ",
    });
    expect(body.redirect_url).toBeNull();
  });
});

describe("web form snippets", () => {
  const url = intakeUrlOf(contactForm, "https://crm.acme.test");

  it("posts to the form's public address", () => {
    expect(url).toBe(
      `https://crm.acme.test/v1/public/forms/${contactForm.form_key}`,
    );
  });

  it("escapes the consent wording it writes into the page", () => {
    const html = browserSnippet(
      {
        ...contactForm,
        consent_required: true,
        consent_wording: 'I agree <script>"x"</script>',
      },
      url,
    );
    expect(html).toContain(
      "I agree &lt;script&gt;&quot;x&quot;&lt;/script&gt;",
    );
    expect(html).toContain('name="consent" required');
  });

  it("signs the same material the server verifies", () => {
    const code = serverSnippet({ ...contactForm, sender: "server" }, url);
    expect(code).toContain(
      `margince-inbound-v1\\nweb-form\\n${contactForm.form_key}\\n\${timestamp}\\n\${nonce}\\n\${body}`,
    );
    expect(code).toContain("process.env.MARGINCE_FORM_SECRET");
    expect(code).not.toContain("mwf_");
  });

  it("sends a server lead again, freshly signed, while the form is busy", async () => {
    const module = serverSnippet({ ...contactForm, sender: "server" }, url)
      .replace('import crypto from "node:crypto";', "")
      .replace("export async function", "async function");
    const statuses = [503, 503, 202];
    const fetch = vi.fn(
      async (_url: string, _init: { headers: Record<string, string> }) =>
        new Response(null, { status: statuses.shift() }),
    );
    const sendLead = new Function(
      "crypto",
      "fetch",
      "process",
      "setTimeout",
      `${module}\nreturn sendLead;`,
    )(
      nodeCrypto,
      fetch,
      { env: { MARGINCE_FORM_SECRET: "s3cret" } },
      (resume: () => void) => resume(),
    ) as (fields: object) => Promise<void>;

    await sendLead({ email: "lead@example.com" });
    expect(fetch).toHaveBeenCalledTimes(3);
    const nonces = fetch.mock.calls.map(
      ([, init]) => init.headers["X-Margince-Nonce"],
    );
    expect(new Set(nonces).size).toBe(3);

    statuses.push(503, 503, 503);
    await expect(sendLead({ email: "lead@example.com" })).rejects.toThrow(
      "Margince refused the lead: 503",
    );
  });
});

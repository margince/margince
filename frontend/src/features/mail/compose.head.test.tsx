/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { messageBox, writeMessage } from "../../design-system/richtext-testing";
import { pickOption } from "../../design-system/select-testing";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installComposeClock, pressSend } from "../../testing/compose.testkit";
import { contactDocuments } from "../../testing/contactdocuments";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import { meFixture } from "../../testing/mefixture";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";
import { editSeedOf } from "./schedulededit";

// The head of the message: who it is to, and the two things a rep could not
// reach from here before — a blind copy, and the paper the mail is about.
//
// Both were on the wire already. The backend has long carried `bcc` and
// `attachment_ids` (ADR-0086/A131), and no surface in the product named
// either: a rep who wanted to send the offer they were writing about had to
// leave the drawer, file it on the record, and start the mail again.

type Sent = { key: string; body: unknown };

const CONTACT = {
  as_of: "2026-08-15T09:00:00Z",
  contact: {
    id: "p-1",
    full_name: "Dana Brandt",
    emails: [
      { email: "dana@brandt.example", is_primary: true },
      // A second address, because the primary is OFFERED into the To line and a
      // value the field already holds stops being suggested — which is the rule
      // the offer is built on, not an accident of this fixture.
      { email: "d.brandt@nordwand.example", is_primary: false },
    ],
  },
  sections_omitted: [],
};

// The contacts around Dana: a colleague at her company and a partner on her deal.
const AROUND_DANA = {
  data: [
    {
      id: "p-2",
      full_name: "Cole League",
      title: "Head of IT",
      primary_email: "cole@nordwand.example",
      employer: { company_id: "co-1", company_name: "Nordwand" },
    },
    {
      id: "p-3",
      full_name: "Petra Partner",
      primary_email: "petra@partner.example",
    },
  ],
  page: { has_more: false },
};

const FILES = {
  data: [
    {
      id: "att-1",
      entity_type: "contact",
      entity_id: "p-1",
      filename: "Offer_Nordwand_v3.pdf",
      byte_size: 412_000,
    },
    {
      id: "att-2",
      entity_type: "contact",
      entity_id: "p-1",
      filename: "Site_survey.jpg",
      byte_size: 2_100_000,
    },
  ],
  page: { has_more: false },
};

const SENT_ACTIVITY = {
  id: "act-9",
  kind: "email",
  occurred_at: "2026-08-15T09:00:00Z",
  is_done: false,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-08-15T09:00:00Z",
  updated_at: "2026-08-15T09:00:00Z",
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stubRoutes(
  overrides: Record<string, () => Response | Promise<Response>> = {},
  docs?: ReturnType<typeof contactDocuments>,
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
      const contactList = docs?.answer(method, url);
      if (contactList) return contactList;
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
      if (key === "GET /connectors") return jsonResponse(CONNECTED_ROSTER);
      if (key === "GET /contacts/p-1/360") return jsonResponse(CONTACT);
      if (
        key === "GET /contacts" &&
        url.searchParams.get("related_to") === "p-1"
      ) {
        return jsonResponse(AROUND_DANA);
      }
      if (key === "GET /attachments") return jsonResponse(FILES);
      if (key === "POST /emails") return jsonResponse(SENT_ACTIVITY, 202);
      if (isPreviewDoor(url.pathname)) {
        return jsonResponse(allowedPreview(previewedAddresses(body)));
      }
      return jsonResponse({ data: [] });
    }),
  );
  return sent;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function drawer() {
  return (
    <ComposeWindow
      entityType="contact"
      entityId="p-1"
      contactId="p-1"
      recordAddress="dana@brandt.example"
      open
      onClose={vi.fn()}
    />
  );
}

/** Everything a send needs beyond the head the test under study is about.
 *
 *  The "why" is answered because these compose an UNANCHORED message: no anchor
 *  read is stubbed, so the composer has nothing to derive the category from and
 *  asks — which is the behaviour compose.test.tsx pins on its own. */
async function fillAndSend(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText("Subject"), "The offer");
  writeMessage("Body", "Attached.");
  await pickOption(
    user,
    screen.getByLabelText(englishCopy["compose.why"]),
    "They asked for it",
  );
  await pressSend(user);
}

function sentMail(sent: Sent[]) {
  return sent.find((r) => r.key === "POST /emails")?.body as
    | Record<string, unknown>
    | undefined;
}

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("the recipient lines", () => {
  // A reader remembers a colleague's name and not their address. The offer is
  // read off the 360 the drawer already holds, so it costs no request and
  // cannot disagree with the page behind it.
  it("offers the record's own contacts by name", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    await user.click(await screen.findByLabelText("To"));
    await user.keyboard("Dana");

    const offered = await screen.findAllByRole("option", {
      name: /Dana Brandt/,
    });
    // Her OTHER address: the one already in the To line is not on offer.
    expect(offered).toHaveLength(1);
  });

  // Writing to Dana and copying her colleague is the ordinary case: the contacts
  // around the contact are offered by name, and picking one addresses them.
  it("offers the contacts around the contact by name", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.click(await screen.findByLabelText("To"));
    await user.keyboard("cole");
    await user.click(
      await screen.findByRole("option", { name: /Cole League/ }),
    );
    expect(screen.queryByRole("option", { name: /Petra Partner/ })).toBeNull();
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)?.to).toEqual([
      "dana@brandt.example",
      "cole@nordwand.example",
    ]);
  });

  // The list is HELP, never a constraint: a first message to somebody nobody
  // has on file is the ordinary case, and a field that refused it would be
  // worse than the plain box it replaced.
  it("still takes an address nobody has on file", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.type(
      await screen.findByLabelText("To"),
      "stranger@example.com{Enter}",
    );
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    // Beside the record's own address, which the drawer offered into the empty
    // field — what the reader typed is added, never substituted.
    expect(sentMail(sent)?.to).toContain("stranger@example.com");
  });
});

describe("where the cursor starts", () => {
  it("starts in the message when To is offered the record's address", async () => {
    stubRoutes();
    render(drawer());
    await screen.findByRole("button", { name: "Remove dana@brandt.example" });
    expect(document.activeElement).toBe(messageBox("Body"));
  });

  it("starts in To when no address is coming into it", async () => {
    stubRoutes();
    render(
      <ComposeWindow
        entityType="contact"
        entityId="p-1"
        open
        onClose={vi.fn()}
      />,
    );
    const to = await screen.findByLabelText("To");
    await waitFor(() => expect(document.activeElement).toBe(to));
  });
});

describe("where the cursor goes once the account is read", () => {
  it("moves to To when the contact it started from has no address", async () => {
    let answer: (response: Response) => void = () => {};
    stubRoutes({
      "GET /companies/co-1/360": () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    render(
      <ComposeWindow
        entityType="company"
        entityId="co-1"
        contactId="p-9"
        open
        onClose={vi.fn()}
      />,
    );
    const to = await screen.findByLabelText("To");
    await waitFor(() =>
      expect(document.activeElement).toBe(messageBox("Body")),
    );

    answer(
      jsonResponse({
        company: { id: "co-1", display_name: "Nordwand" },
        contacts: {
          data: [
            {
              contact_id: "p-9",
              full_name: "Ines Ohnemail",
              primary_email: null,
              attachable: true,
            },
          ],
        },
        sections_omitted: [],
      }),
    );

    await waitFor(() => expect(document.activeElement).toBe(to));
  });
});

describe("an address line pasted or typed as a list", () => {
  it("makes one recipient per address, whatever splits them", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.click(await screen.findByLabelText("To"));
    await user.paste(
      "a@one.example, b@two.example; c@three.example d@four.example",
    );
    await user.keyboard("{Enter}");
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)?.to).toEqual([
      "dana@brandt.example",
      "a@one.example",
      "b@two.example",
      "c@three.example",
      "d@four.example",
    ]);
  });

  it("takes the address out of an Outlook line, and none twice", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    const to = await screen.findByLabelText("To");
    await user.type(
      to,
      "Dana Brandt <dana@brandt.example>; Milo Fenn <milo@nordwand.example>{Enter}",
    );

    expect(
      screen.getAllByRole("button", { name: "Remove dana@brandt.example" }),
    ).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: "Remove milo@nordwand.example" }),
    ).toBeTruthy();
  });

  it("keeps a part that is no address in the box, and names it", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    const to = await screen.findByLabelText<HTMLInputElement>("To");
    await user.click(to);
    await user.paste("not-an-address, e@five.example");

    expect(
      screen.getByRole("button", { name: "Remove e@five.example" }),
    ).toBeTruthy();
    expect(to.value).toBe("not-an-address");
    expect(
      await screen.findByText(
        "Not an email address: not-an-address. Correct it or remove it.",
      ),
    ).toBeTruthy();

    await user.clear(to);
    await user.type(to, "{Enter}");
    expect(screen.queryByText(/Not an email address/)).toBeNull();
  });

  it("holds Send while a line keeps refused text, and frees it once cleared", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    const to = await screen.findByLabelText<HTMLInputElement>("To");
    await user.type(to, "not-an-address{Enter}");
    const send = () =>
      screen.getByRole<HTMLButtonElement>("button", { name: "Send" });

    expect(send().getAttribute("aria-disabled")).toBe("true");
    expect(
      screen.getByText(englishCopy["compose.sendWaitsForAddress"]),
    ).toBeTruthy();

    await user.clear(to);
    expect(takesPress(send())).toBe(true);
    await fillAndSend(user);
    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)?.to).toEqual(["dana@brandt.example"]);
  });

  it("commits Cc on a semicolon, and names a wrong part there too", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    await user.click(await screen.findByRole("button", { name: "Cc and Bcc" }));
    await user.type(screen.getByLabelText("Cc"), "f@six.example;nope;");

    expect(
      screen.getByRole("button", { name: "Remove f@six.example" }),
    ).toBeTruthy();
    expect(
      await screen.findByText(
        "Not an email address: nope. Correct it or remove it.",
      ),
    ).toBeTruthy();
  });
});

describe("the copies", () => {
  // Copies are the rare half of addressing, and always-drawn rows made every
  // ordinary mail read as a form with empty fields in it. Bcc is also the one
  // field that reaches somebody the recipients cannot see, which is worth an
  // explicit press.
  it("are one link until they are asked for", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    await screen.findByLabelText("To");
    expect(screen.queryByLabelText("Cc")).toBeNull();
    expect(screen.queryByLabelText("Bcc")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Cc and Bcc" }));
    expect(await screen.findByLabelText("Cc")).toBeTruthy();
    expect(screen.getByLabelText("Bcc")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Cc and Bcc" })).toBeNull();
  });

  it("travels on the send once the reader fills it", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.click(await screen.findByRole("button", { name: "Cc and Bcc" }));
    await user.type(
      screen.getByLabelText("Bcc"),
      "records@brandt.example{Enter}",
    );
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)?.bcc).toEqual(["records@brandt.example"]);
  });

  // A mail nobody blind-copied sends no key at all, rather than an empty list.
  it("sends no key when nobody was blind-copied", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await screen.findByLabelText("To");
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)).not.toHaveProperty("bcc");
  });
});

describe("what the message carries", () => {
  it("attaches paper already filed on the record", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    await user.click(
      await screen.findByRole("button", { name: /^Offer_Nordwand_v3\.pdf/ }),
    );
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    // NAMED BY ID, never uploaded here: the send snapshots each file, so what
    // travels is a set of references.
    expect(sentMail(sent)?.attachment_ids).toEqual(["att-1"]);
  });

  it("counts the sent file in a recipient's Documents tab", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const docs = contactDocuments(1);
    stubRoutes(
      {
        "POST /emails": () => {
          docs.becomes(2);
          return jsonResponse(SENT_ACTIVITY, 202);
        },
      },
      docs,
    );
    render(
      <>
        {docs.strip}
        {drawer()}
      </>,
    );
    await docs.shows(1);

    // The drawer is open on the same contact, so it offers that contact's file.
    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    await user.click(
      await screen.findByRole("button", { name: /^file-0\.pdf/ }),
    );
    await fillAndSend(user);

    await docs.shows(2);
  });

  it("counts a file uploaded from the drawer in the contact's Documents tab", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const docs = contactDocuments(1);
    stubRoutes(
      {
        "POST /attachments": () => {
          docs.becomes(2);
          return jsonResponse(
            {
              id: "att-new",
              entity_type: "contact",
              entity_id: "p-1",
              filename: "pricing.txt",
              source: "upload",
              created_at: "2026-08-15T09:00:00Z",
            },
            201,
          );
        },
      },
      docs,
    );
    render(
      <>
        {docs.strip}
        {drawer()}
      </>,
    );
    await docs.shows(1);

    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    await user.upload(
      await screen.findByLabelText("Upload file"),
      new File(["Offer"], "pricing.txt", { type: "text/plain" }),
    );

    await docs.shows(2);
  });

  it("takes a file back off before the send", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes();
    render(drawer());

    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    await user.click(
      await screen.findByRole("button", { name: /^Offer_Nordwand_v3\.pdf/ }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: /^Remove Offer_Nordwand_v3\.pdf/,
      }),
    );
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)).not.toHaveProperty("attachment_ids");
  });

  // A file already on the message shows as held, and pressing it again takes
  // it off. A message never carries a second copy of one document.
  it("holds a file the message carries once, and a second press takes it off", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    render(drawer());

    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    const row = await screen.findByRole("button", {
      name: /^Offer_Nordwand_v3\.pdf/,
    });
    await user.click(row);

    const held = () =>
      screen
        .getByRole("button", { name: /^Offer_Nordwand_v3\.pdf/ })
        .getAttribute("aria-pressed");
    await waitFor(() => expect(held()).toBe("true"));
    await user.click(row);
    await waitFor(() => expect(held()).toBe("false"));
  });
});

// --- Where a message files, per record kind --------------------------------
//
// The picker is drawn only where a project is actually connected: a dropdown
// over nothing asks a reader to open a menu to discover there is no choice.
// What differs by record is where the connected set COMES from, and two of the
// five reached none — a message written from a contact or from a project landed
// unfiled while the composer showed no way to say otherwise.

const PROJECT = {
  id: "proj-1",
  name: "Nordwand retrofit",
  key: "NW-12",
  phase: "delivering",
  company_id: "company-1",
  version: 1,
};

const COMPANY_360 = {
  company: { id: "company-1", name: "Nordwand GmbH" },
  contacts: {
    data: [
      {
        contact_id: "per-2",
        attachable: true,
        full_name: "Milo Fenn",
        primary_email: "milo@nordwand.example",
      },
    ],
  },
  projects: [PROJECT],
  sections_omitted: [],
};

function fileStubs(
  overrides: Record<string, () => Response | Promise<Response>> = {},
) {
  return stubRoutes({
    "GET /projects/proj-1": () => jsonResponse(PROJECT),
    "GET /companies/company-1/360": () => jsonResponse(COMPANY_360),
    ...overrides,
  });
}

describe("the project a message files under", () => {
  // A contact page reached NO project set at all: the composer offered a
  // filing it could never make, so a mail about the retrofit landed on the
  // contact and nowhere else.
  it("offers the contact's own projects on a contact", async () => {
    stubRoutes({
      "GET /contacts/p-1/360": () =>
        jsonResponse({ ...CONTACT, projects: [PROJECT] }),
    });
    render(drawer());

    expect(await screen.findByLabelText("Project")).toBeTruthy();
  });

  // Nothing connected is nothing to ask about. The fixture at the top of this
  // file carries no projects, which is the ordinary contact.
  it("hides the project picker when no project is connected", async () => {
    stubRoutes();
    render(drawer());

    await screen.findByLabelText("To");
    expectNoProjectToOffer();
  });

  // A message written FROM a project is about that project. There is no other
  // filing it could mean, and deriving one from a thread would leave the
  // record's own mail unfiled against the record it was written from.
  it("files a project's own mail under it, chosen and visible", async () => {
    fileStubs();
    render(
      <ComposeWindow
        entityType="project"
        entityId="proj-1"
        open
        onClose={vi.fn()}
      />,
    );

    // The sole live project is the default, SHOWN in the picker rather than
    // sent silently.
    await waitFor(() =>
      expect(screen.getByLabelText("Project").textContent).toContain("NW-12"),
    );
  });

  it("sends a project's mail linked to the project", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = fileStubs();
    render(
      <ComposeWindow
        entityType="project"
        entityId="proj-1"
        open
        onClose={vi.fn()}
      />,
    );

    await user.type(
      await screen.findByLabelText("To"),
      "milo@nordwand.example{Enter}",
    );
    await fillAndSend(user);

    await waitFor(() => expect(sentMail(sent)).toBeTruthy());
    expect(sentMail(sent)?.links).toEqual([
      { entity_type: "project", entity_id: "proj-1" },
    ]);
  });

  // The account behind the project is where its contacts come from: a project is
  // not a contact and has no roster of its own.
  it("offers the account's contacts on a project", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    fileStubs();
    render(
      <ComposeWindow
        entityType="project"
        entityId="proj-1"
        open
        onClose={vi.fn()}
      />,
    );

    await user.click(await screen.findByLabelText("To"));

    expect(
      await screen.findByRole("option", { name: /Milo Fenn/ }),
    ).toBeTruthy();
  });

  // A closed project is history, and a message written today is not about
  // history — so the picker stands down exactly as it does with none connected.
  it("offers no closed project", async () => {
    fileStubs({
      "GET /projects/proj-1": () =>
        jsonResponse({ ...PROJECT, phase: "closed" }),
    });
    render(
      <ComposeWindow
        entityType="project"
        entityId="proj-1"
        open
        onClose={vi.fn()}
      />,
    );

    await screen.findByLabelText("To");
    expectNoProjectToOffer();
  });
});

// A customer's thread can be filed under the project of another of its deals.
// Replying from a deal is about that deal, so its own project is the default.
describe("a reply written from a deal", () => {
  it("suggests the deal's own project over the thread's", async () => {
    const other = { ...PROJECT, id: "proj-2", name: "Reporting", key: "RP-3" };
    fileStubs({
      "GET /deals/deal-1": () =>
        jsonResponse({
          id: "deal-1",
          name: "Retrofit",
          project_id: "proj-1",
          company_id: "company-1",
        }),
      "GET /activities/act-1": () =>
        jsonResponse({
          id: "act-1",
          kind: "email",
          thread_key: "t-1",
          links: [{ entity_type: "project", entity_id: "proj-2" }],
        }),
      "GET /projects/proj-2": () => jsonResponse(other),
      "GET /companies/company-1/360": () =>
        jsonResponse({
          ...COMPANY_360,
          projects: [PROJECT, other].map(({ id, name, key, phase }) => ({
            project_id: id,
            name,
            key,
            phase,
          })),
        }),
    });
    render(
      <ComposeWindow
        entityType="deal"
        entityId="deal-1"
        activityId="act-1"
        open
        onClose={vi.fn()}
      />,
    );

    await waitFor(() =>
      expect(screen.getByLabelText("Project").textContent).toContain("NW-12"),
    );
  });
});

function expectNoProjectToOffer() {
  expect(screen.queryByLabelText("Project")).toBeNull();
  expect(screen.queryByText("No project")).toBeNull();
}

describe("a scheduled message opened to be written again", () => {
  it("brings back its formatting and its files", async () => {
    stubRoutes();
    render(
      <ComposeWindow
        edit={editSeedOf({
          id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
          status: "scheduled",
          scheduled_at: "2026-08-16T09:00:00Z",
          scheduled_tz: browserZone(),
          subject: "The renewal quote",
          to: ["dana@brandt.example"],
          body: "Hi Dana, here is the renewal quote. The terms are on the site.",
          html_body:
            '<p>Hi Dana, here is the <strong>renewal quote</strong>. The terms are on <a href="https://nordwand.example/terms">the site</a>.</p>',
          attachments: [
            {
              id: "att-1",
              filename: "Offer_Nordwand_v3.pdf",
              content_type: "application/pdf",
              byte_size: 412_000,
            },
          ],
          draft_ref: "vd-1",
          links: [{ entity_type: "contact", entity_id: "p-1" }],
          version: 1,
          created_at: "2026-08-14T09:00:00Z",
          updated_at: "2026-08-14T09:00:00Z",
        })}
        entityType="contact"
        entityId="p-1"
        contactId="p-1"
        open
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText("Offer_Nordwand_v3.pdf")).toBeTruthy();
    expect(screen.getByRole("link", { name: "the site" })).toBeTruthy();
  });
});

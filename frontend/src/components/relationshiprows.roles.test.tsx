/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SEARCH_DEBOUNCE_MS } from "../design-system/debouncedsearch";
import { type Locale, LocaleProvider, translate } from "../i18n";
import { renderWithQueryClient } from "../testing/queryrender";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import { jsonResponse, stubWithSession } from "../testing/story-utils";
import { RelationshipsTab } from "./relationshiprows";

const DEAL = "01a02e25-a5ac-7099-8099-581cbf001a99";
const CONTACT = "01a02be9-2293-75d2-9dd2-3027d9b63dc2";
const COMPANY = "01a02e25-b6bd-7099-8099-581cbf001b77";
const PROJECT = "01a02e25-c7ce-7099-8099-581cbf001c55";

type RoleKind =
  | "deal_stakeholder"
  | "project_stakeholder"
  | "billing_contact"
  | "employment";

function seat(role: string, kind: RoleKind = "deal_stakeholder") {
  return {
    id: "rel-1",
    kind,
    ...(kind === "deal_stakeholder"
      ? { deal_id: DEAL }
      : { company_id: COMPANY }),
    ...(kind === "project_stakeholder" ? { project_id: PROJECT } : {}),
    contact_id: CONTACT,
    role,
    can_archive: true,
    can_update: true,
    is_current_primary: false,
    source: "manual",
    captured_by: "human:u-1",
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  };
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// Opens the edit form on one seated role, optionally retypes it, and saves.
// A deal seat opens from the deal's tab, the other kinds from the company's.
async function editSeat(
  locale: Locale,
  stored: string,
  retype?: string,
  kind: RoleKind = "deal_stakeholder",
): Promise<{ shown: string; patched: unknown }> {
  const patched: unknown[] = [];
  stubWithSession(
    {
      "GET /relationships": () =>
        jsonResponse({
          data: [seat(stored, kind)],
          page: { next_cursor: null },
        }),
      [`GET /contacts/${CONTACT}`]: () =>
        jsonResponse({ id: CONTACT, full_name: "Mai Trần" }),
      "PATCH /relationships/rel-1": (body) => {
        patched.push(body);
        return jsonResponse({ ...seat(stored, kind), version: 2 });
      },
    },
    { relationship: ["read", "create", "update", "delete"] },
  );
  const user = userEvent.setup();
  renderWithQueryClient(
    <LocaleProvider initial={locale}>
      <RelationshipsTab
        scope={
          kind === "deal_stakeholder"
            ? { deal_id: DEAL }
            : { company_id: COMPANY }
        }
      />
    </LocaleProvider>,
  );
  await user.click(await screen.findByTestId("edit-record"));
  const dialog = within(await screen.findByRole("dialog"));
  const role = dialog.getByRole("textbox", {
    name: translate(locale, "rel.role"),
  });
  const shown = role instanceof HTMLInputElement ? role.value : "";
  if (retype !== undefined) {
    await user.clear(role);
    await user.type(role, retype);
  }
  await user.click(
    dialog.getByRole("button", { name: translate(locale, "record.save") }),
  );
  await waitFor(() => expect(patched).toHaveLength(1));
  return { shown, patched: patched[0] };
}

describe("editing a stakeholder's role", () => {
  it.each(["en", "de", "vi"] as const)(
    "shows the role in the reader's words and keeps its key (%s)",
    async (locale) => {
      const { shown, patched } = await editSeat(locale, "champion");
      expect(shown).toBe(translate(locale, "co.roleLabel.champion"));
      expect(patched).toMatchObject({ role: "champion" });
    },
  );

  it.each(["en", "de", "vi"] as const)(
    "saves a deal role typed in any case and spacing by its key (%s)",
    async (locale) => {
      const label = translate(locale, "co.roleLabel.economic_buyer");
      const { patched } = await editSeat(
        locale,
        "champion",
        ` ${label.toUpperCase().replaceAll(" ", "  ")} `,
      );
      expect(patched).toMatchObject({ role: "economic_buyer" });
    },
  );

  // A free-text role shows with spaces for its underscores. Saved untouched,
  // it keeps the spelling it was stored with.
  it("keeps a free-text role it shows in other words", async () => {
    const { shown, patched } = await editSeat("en", "technical_lead");
    expect(shown).toBe("technical lead");
    expect(patched).toMatchObject({ role: "technical_lead" });
  });

  // A free-text role may spell a deal role's words.
  it.each(["Champion", "economic buyer"])(
    "keeps the stored spelling %s when saved untouched",
    async (stored) => {
      const { shown, patched } = await editSeat("en", stored);
      expect(shown).toBe(stored);
      expect(patched).toMatchObject({ role: stored });
    },
  );
});

// The server judges these roles against closed lists, so a label sent back
// as typed would be refused.
describe("editing a project or billing role from a company", () => {
  it.each(["en", "de", "vi"] as const)(
    "shows a project role in the reader's words and keeps its key (%s)",
    async (locale) => {
      const { shown, patched } = await editSeat(
        locale,
        "delivery_lead",
        undefined,
        "project_stakeholder",
      );
      expect(shown).toBe(translate(locale, "project.role.delivery_lead"));
      expect(patched).toMatchObject({ role: "delivery_lead" });
    },
  );

  it.each(["en", "de", "vi"] as const)(
    "saves a project role typed in the reader's words by its key (%s)",
    async (locale) => {
      const { patched } = await editSeat(
        locale,
        "sponsor",
        translate(locale, "project.role.project_lead"),
        "project_stakeholder",
      );
      expect(patched).toMatchObject({ role: "project_lead" });
    },
  );

  it.each(["en", "de", "vi"] as const)(
    "shows a billing capacity in the reader's words and keeps its key (%s)",
    async (locale) => {
      const { shown, patched } = await editSeat(
        locale,
        "accounts_payable",
        translate(locale, "billing.role.approver"),
        "billing_contact",
      );
      expect(shown).toBe(translate(locale, "billing.role.accountsPayable"));
      expect(patched).toMatchObject({ role: "approver" });
    },
  );
});

// A job title is free text, so a word from a closed list goes as typed.
describe("editing an employment role from a company", () => {
  it.each(["Champion", "Approver"])(
    "sends the job title %s as typed",
    async (title) => {
      const { patched } = await editSeat("en", "Engineer", title, "employment");
      expect(patched).toMatchObject({ role: title });
    },
  );
});

describe("a row's reading and a refused removal", () => {
  it("reads a deal role in the reader's words in the row, never as its key", async () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [seat("economic_buyer")],
            page: { next_cursor: null },
          }),
        [`GET /contacts/${CONTACT}`]: () =>
          jsonResponse({ id: CONTACT, full_name: "Mai Trần" }),
      },
      { relationship: ["read", "update"] },
    );
    renderWithQueryClient(
      <LocaleProvider initial="vi">
        <RelationshipsTab scope={{ deal_id: DEAL }} />
      </LocaleProvider>,
    );

    const table = await screen.findByRole("table");
    expect(
      await within(table).findByRole("cell", {
        name: translate("vi", "co.roleLabel.economic_buyer"),
      }),
    ).toBeTruthy();
    expect(within(table).queryByText("economic_buyer")).toBeNull();
  });

  it("keeps the remove dialog open and says why the server refused", async () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [seat("champion", "employment")],
            page: { next_cursor: null },
          }),
        [`GET /contacts/${CONTACT}`]: () =>
          jsonResponse({ id: CONTACT, full_name: "Mai Trần" }),
        "DELETE /relationships/rel-1": () =>
          jsonResponse(
            {
              type: "about:blank",
              title: "Relationship in use",
              status: 409,
              detail: "This edge is the contact's current primary employment.",
            },
            409,
          ),
      },
      { relationship: ["read", "create", "update", "delete"] },
    );
    const user = userEvent.setup();
    renderWithQueryClient(<RelationshipsTab scope={{ company_id: COMPANY }} />);

    await user.click(await screen.findByTestId("remove-relationship"));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Remove",
      }),
    );

    expect((await screen.findByRole("alert")).textContent).toContain(
      "This edge is the contact's current primary employment.",
    );
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});

describe("the row's remove", () => {
  it("is named for the record at the other end, and asks before it removes", async () => {
    let removed = false;
    stubWithSession(
      {
        ...recordNamesRoutes({ contact: { [CONTACT]: "Mai Trần" } }),
        "GET /relationships": () =>
          jsonResponse({
            data: [seat("champion", "employment")],
            page: { next_cursor: null },
          }),
        "DELETE /relationships/rel-1": () => {
          removed = true;
          return new Response(null, { status: 204 });
        },
      },
      { relationship: ["read", "create", "update", "delete"] },
    );
    const user = userEvent.setup();
    renderWithQueryClient(<RelationshipsTab scope={{ company_id: COMPANY }} />);

    const verb = translate("en", "rel.remove");
    await user.click(
      await screen.findByRole("button", {
        name: translate("en", "table.rowVerb", { verb, name: "Mai Trần" }),
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    expect(removed).toBe(false);
    expect(dialog.getByRole("button", { name: verb }).className).toContain(
      "btn-danger",
    );
  });
});

describe("the row dialogs", () => {
  it.each([
    ["deal_stakeholder", "Edit stakeholder", "Remove stakeholder?"],
    ["employment", "Edit relationship", "Remove relationship?"],
  ] as const)(
    "name what a %s row's edit and removal act on",
    async (kind, editTitle, removeTitle) => {
      stubWithSession(
        {
          "GET /relationships": () =>
            jsonResponse({
              data: [seat("champion", kind)],
              page: { next_cursor: null },
            }),
          [`GET /contacts/${CONTACT}`]: () =>
            jsonResponse({ id: CONTACT, full_name: "Mai Trần" }),
        },
        { relationship: ["read", "create", "update", "delete"] },
      );
      const user = userEvent.setup();
      renderWithQueryClient(
        <RelationshipsTab
          scope={
            kind === "deal_stakeholder"
              ? { deal_id: DEAL }
              : { company_id: COMPANY }
          }
        />,
      );
      await user.click(await screen.findByTestId("edit-record"));
      expect(
        within(await screen.findByRole("dialog")).getByRole("heading", {
          name: editTitle,
        }),
      ).toBeTruthy();
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await user.click(screen.getByTestId("remove-relationship"));
      expect(
        within(await screen.findByRole("dialog")).getByRole("heading", {
          name: removeTitle,
        }),
      ).toBeTruthy();
    },
  );
});

describe("the panel's verbs", () => {
  const PARTNER = "01a02e25-d8df-7099-8099-581cbf001d33";
  const ROLE = {
    relationship: ["read", "create", "update", "delete"],
    contact: ["read", "update"],
    company: ["read", "update"],
  } as const;
  const actionsHead = { name: translate("en", "table.actions") };

  // One job, which hangs on the contact, and one partnership, which hangs on
  // the company: the server answers each edge from its own record.
  function showTab(
    writes: Readonly<{ contact: boolean; company: boolean }>,
    {
      refusedReasonId,
      role = ROLE,
      seat = "full",
      removes = true,
    }: Readonly<{
      refusedReasonId?: string;
      role?: Parameters<typeof stubWithSession>[1];
      seat?: "full" | "read";
      removes?: boolean;
    }> = {},
  ) {
    const answers = (may: boolean) => ({
      can_update: may,
      can_archive: may && removes,
    });
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [
              { ...edge("job", "employment"), ...answers(writes.contact) },
              {
                ...edge("partnership", "partner_of"),
                contact_id: null,
                counterparty_company_id: PARTNER,
                ...answers(writes.company),
              },
            ],
            page: { next_cursor: null },
          }),
        "GET /contacts": () =>
          jsonResponse({
            data: [
              { id: CONTACT, full_name: "Mai Trần", writable: true },
              { id: "c-theirs", full_name: "Mai Lê", writable: false },
            ],
            page: { next_cursor: null },
          }),
        [`GET /contacts/${CONTACT}`]: () =>
          jsonResponse({ id: CONTACT, full_name: "Mai Trần" }),
        [`GET /companies/${PARTNER}`]: () =>
          jsonResponse({ id: PARTNER, display_name: "Nordlicht GmbH" }),
      },
      role,
      { seat },
    );
    renderWithQueryClient(
      <LocaleProvider initial="en">
        <p id="archived">This company is archived.</p>
        <RelationshipsTab
          scope={{ company_id: COMPANY }}
          scopeWritable={writes.company}
          refusedReasonId={refusedReasonId}
        />
      </LocaleProvider>,
    );
  }

  // A job and a partnership row, as the shared seat fixture writes one.
  const edge = (id: string, kind: "employment" | "partner_of") => ({
    ...seat("advisor", "employment"),
    id,
    kind,
  });

  // The verbs each row draws, by the kind the row names.
  async function verbsByRow() {
    await screen.findByRole("table");
    const rowOf = (kind: "employment" | "partnerOf") => {
      const row = screen
        .getByText(translate("en", `rel.kind.${kind}`))
        .closest("tr");
      if (!row) throw new Error(`no ${kind} row`);
      return within(row)
        .queryAllByRole("button")
        .map(
          (button) => button.getAttribute("aria-label") ?? button.textContent,
        );
    };
    return { job: rowOf("employment"), partnership: rowOf("partnerOf") };
  }
  const BOTH = [translate("en", "rel.edit"), translate("en", "rel.remove")];

  async function openAdd() {
    vi.useFakeTimers({ shouldAdvanceTime: true, advanceTimeDelta: 5 });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    await user.click(await screen.findByTestId("add-relationship"));
    return { user, dialog: within(await screen.findByRole("dialog")) };
  }

  it("follows the contact for a reader who may change it and not the company", async () => {
    showTab({ contact: true, company: false });
    expect(await verbsByRow()).toEqual({ job: BOTH, partnership: [] });
  });

  it("follows the company for a reader who may change it and not the contact", async () => {
    showTab({ contact: false, company: true });
    expect(await verbsByRow()).toEqual({ job: [], partnership: BOTH });
  });

  it("draws the edges alone, with no actions column, for a reader who may change neither", async () => {
    showTab({ contact: false, company: false });
    expect(await verbsByRow()).toEqual({ job: [], partnership: [] });
    expect(screen.queryByRole("columnheader", actionsHead)).toBeNull();
  });

  it("keeps Edit where the server refuses only the removal", async () => {
    showTab({ contact: true, company: false }, { removes: false });
    expect((await verbsByRow()).job).toEqual([translate("en", "rel.edit")]);
    expect(screen.getByRole("columnheader", actionsHead)).toBeTruthy();
  });

  it("draws no verb on a read seat, whatever each edge answers", async () => {
    showTab({ contact: true, company: true }, { seat: "read" });
    expect(await verbsByRow()).toEqual({ job: [], partnership: [] });
    expect(screen.queryByTestId("add-relationship")).toBeNull();
  });

  // The server freezes an archived company's own edges, so its answers would
  // take the verbs away; the page keeps them and says why.
  it("keeps every verb on an archived company, refused by its sentence", async () => {
    showTab({ contact: true, company: false }, { refusedReasonId: "archived" });
    expect(await verbsByRow()).toEqual({ job: BOTH, partnership: BOTH });
    for (const verb of [
      "add-relationship",
      "edit-record",
      "remove-relationship",
    ]) {
      for (const button of screen.getAllByTestId(verb)) {
        expect(button.getAttribute("aria-disabled")).toBe("true");
        expect(button.getAttribute("aria-describedby")).toBe("archived");
      }
    }
  });

  it("offers Add for a job alone when only the contacts can be written", async () => {
    showTab({ contact: true, company: false });
    const { user, dialog } = await openAdd();
    // One kind is no choice, so the form asks for the contact at once.
    expect(
      dialog.queryByRole("combobox", { name: translate("en", "rel.kind") }),
    ).toBeNull();
    await user.type(dialog.getByRole("combobox", { name: /^Contact/ }), "mai");
    act(() => {
      vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
    });

    const theirs = await dialog.findByRole("option", { name: /^Mai Lê/ });
    expect(theirs.getAttribute("aria-disabled")).toBe("true");
    expect(theirs.textContent).toContain(
      translate("en", "contact.attachRefused"),
    );
    expect(
      dialog
        .getByRole("option", { name: "Mai Trần" })
        .getAttribute("aria-disabled"),
    ).not.toBe("true");
  });

  it("offers Add for every kind on a company the reader may change", async () => {
    showTab({ contact: true, company: true });
    const { dialog } = await openAdd();
    expect(
      dialog.getByRole("combobox", { name: translate("en", "rel.kind") }),
    ).toBeTruthy();
  });

  it("offers no Add to a role that may change neither contacts nor this company", async () => {
    showTab(
      { contact: false, company: false },
      { role: { ...ROLE, contact: ["read"] } },
    );
    await screen.findByRole("table");
    expect(screen.queryByTestId("add-relationship")).toBeNull();
  });
});

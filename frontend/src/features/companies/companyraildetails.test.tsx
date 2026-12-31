/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type OpenSource, OpenSourceProvider } from "../../lib/opensource";
import { jsonResponse } from "../../testing/company.fixtures";
import { meFixture } from "../../testing/mefixture";
import { CompanyRail } from "./companyrail";
import { useSidecarFieldFlow } from "./companyraildetails";

// The company's register facts under More details. One is the VAT number,
// which More details' Edit opens on its own write. The other is the postal
// address, six parts in that same section's form. The registered address is a
// Profile tab field (companyprofiledetails.test.tsx), never a row of this column.

type Company = components["schemas"]["Company"];
type ProfileField = components["schemas"]["CompanyProfileField"];

// A COMPLETE Company, not a cast one: a fixture asserted into the contract
// type can drop a required field and still compile, so the test would go on
// passing after the wire shape moved under it.
const COMPANY: Company = {
  id: "o-1",
  // The server answers this per row; a fixture without it reads as NOT
  // writable, which is the correct fail-closed default and would strip the
  // edit affordances these tests are about.
  writable: true,
  display_name: "Brandt Automotive GmbH",
  status: "customer",
  owner_id: "u-1",
  industry: "automotive",
  captured_by: "human:u-author",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// The same record with one address part filled. Typed, so a part name the wire
// stops carrying fails here rather than asserting on a field nobody reads.
const COMPANY_WITH_CITY: Company = { ...COMPANY, address: { city: "Berlin" } };

// The six part labels, in the order the grid draws them.
const PART_LABELS = [
  "Street and number",
  "Address line 2",
  "Postal code",
  "City",
  "State or region",
  "Country",
];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The grant is what makes the rows editable, which is the state the collapse is
// about: a viewer who may not write sees values, and an empty address draws no
// invitation to hide in the first place.
function stub(
  profileFields: readonly ProfileField[] = [],
  answers: { patch?: () => Response; vatCheck?: () => Response } = {},
) {
  const calls: {
    method: string;
    pathname: string;
    body: string;
    ifMatch: string | null;
  }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      calls.push({
        method: request.method,
        pathname,
        // Read here rather than in the assertion: the body stream is consumed
        // once, and a later read would come back empty.
        body: request.method === "GET" ? "" : await request.text(),
        ifMatch: request.headers.get("If-Match"),
      });
      if (pathname.endsWith("/me")) {
        return json(meFixture({ allow: { company: ["read", "update"] } }));
      }
      if (pathname.endsWith("/profile-fields")) {
        return json({ data: profileFields });
      }
      // The tags row reads its own list. Answered as empty rather than left to
      // the fallthrough below, whose rows are colleagues, not tags: a tag row
      // built from a colleague has no assignment date to print.
      if (pathname.endsWith("/tags")) {
        return json({ data: [] });
      }
      // The verdict the VAT mark reads. Answered here rather than left to fall
      // through: the mark draws NOTHING until this settles, so a stub that gave
      // it a list shape would render no mark and a test asserting its absence
      // would pass for the wrong reason.
      if (pathname.endsWith("/vat-check")) {
        return answers.vatCheck?.() ?? new Response(null, { status: 204 });
      }
      if (request.method === "PATCH") {
        return answers.patch?.() ?? json({});
      }
      return json({
        data: [{ id: "u-1", display_name: "Mira Voss" }],
        page: { has_more: false, next_cursor: null },
      });
    }),
  );
  return calls;
}

function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "content-type": "application/json" },
  });
}

// A sidecar claim as the wire carries it. Complete rather than cast, for the
// same reason COMPANY is: a fixture missing a required field still compiles.
function profileField(
  field: ProfileField["field"],
  value: string,
): ProfileField {
  return {
    id: `pf-${field}`,
    field,
    value,
    source: "site_read",
    captured_by: "agent:deepread",
    updated_at: "2026-06-01T08:00:00Z",
    // The version a correction pins. Omitting it would model a row the server
    // does not send and leave the precondition untested.
    version: 4,
  };
}

function renderGrid(company: Company, openSource: OpenSource = vi.fn()) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <OpenSourceProvider openSource={openSource}>
          <CompanyRail company={company} loading={false} />
        </OpenSourceProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return client;
}

// Settles the grid on the grant read, which offers More details' Edit.
async function renderSettledGrid(
  company: Company,
  profileFields: readonly ProfileField[] = [],
  answers: { patch?: () => Response; vatCheck?: () => Response } = {},
) {
  const calls = stub(profileFields, answers);
  renderGrid(company);
  await screen.findByRole("button", { name: "Edit More details" });
  return calls;
}

type User = ReturnType<typeof userEvent.setup>;

// More details' Edit lists the VAT number as a change of its own. It is offered
// only once the sidecar read has answered, so finding it settles that read too.
async function openVatEditor(user: User) {
  await user.click(screen.getByRole("button", { name: "Edit More details" }));
  await user.click(
    await screen.findByRole("button", { name: "Change VAT ID" }),
  );
}

// More details is a fold, closed until the reader opens it. It remembers being
// opened, so an earlier test may have left it open.
async function openMoreDetails(user: User) {
  const label = screen.getByText(englishCopy["record.details.more"], {
    selector: ".disclosure-label",
  });
  if (!label.closest("details")?.open) {
    await user.click(label);
  }
}

const vatBox = () => screen.getByRole("textbox", { name: "VAT ID" });

// The two legal-identity fields that live only in the evidence sidecar. Before
// these rows a rep could read a VAT number the crawl had found and could not
// state one it had missed — and most sites print no imprint at all, so the
// field a contact most often knows was the field they could never record.
describe("the legal identity a contact can state", () => {
  it("draws no row for an unstated VAT number and none for the registry address, yet offers the VAT number in Edit", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(COMPANY);
    await openMoreDetails(user);

    expect(screen.queryByText("VAT ID")).toBeNull();
    expect(
      screen.queryByText(englishCopy["co.vat.registeredAddress"]),
    ).toBeNull();
    await user.click(screen.getByRole("button", { name: "Edit More details" }));
    expect(
      await screen.findByRole("button", { name: "Change VAT ID" }),
    ).toBeVisible();
  });

  it("opens the VAT number's own editor from More details' Edit", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(COMPANY);
    await openVatEditor(user);
    expect(await screen.findByRole("dialog", { name: "VAT ID" })).toBeVisible();
    expect(vatBox()).toHaveFocus();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      screen.getByRole("button", { name: "Edit More details" }),
    ).toHaveFocus();
  });

  // The defect the whole move is about: this verdict used to live on another
  // tab behind a collapsed section, so a reader looking straight at the number
  // never met it. A test that only proved the mark RENDERS would have passed
  // for the old surface too — what has to be held is that it renders HERE.
  it("carries the register's verdict beside the number it answers for", async () => {
    await renderSettledGrid(
      COMPANY,
      [profileField("register_vat", "DE811907980")],
      {
        vatCheck: () =>
          json({
            company_id: "o-1",
            vat_number: "DE811907980",
            status: "valid",
            checked_at: "2026-08-14T09:12:00Z",
          }),
      },
    );

    // In the same row as the number, which is the entire point.
    const mark = await screen.findByRole("button", { name: "VAT ID: Valid" });
    const row = screen.getByText("DE811907980").closest(".factlist-value");
    expect(row).toContainElement(mark);
  });

  // The grant is held and the RECORD is not writable — the case the button's
  // old gate could not see. POST /companies/{id}/vat-check runs
  // EnsureWritableLive on this company, so a rep holding `company:
  // update` who does not own the account was offered a check that comes back
  // refused on click.
  //
  // Asserted from the grid rather than from the mark alone: the mark is told
  // whether it may ask, so a unit test of the mark cannot show that the answer
  // it is told is the record's.
  it("offers no register check on a company the reader may not write", async () => {
    const user = userEvent.setup();
    // Not renderSettledGrid: its settle signal is an EDIT affordance, and a
    // grid this reader cannot write draws none. The number itself is the
    // signal here.
    stub([profileField("register_vat", "DE811907980")], {
      vatCheck: () =>
        json({
          company_id: "o-1",
          vat_number: "DE811907980",
          status: "valid",
          checked_at: "2026-08-14T09:12:00Z",
        }),
    });
    renderGrid({ ...COMPANY, writable: false });
    await openMoreDetails(user);

    await user.click(
      await screen.findByRole("button", { name: "VAT ID: Valid" }),
    );

    // The verdict is still theirs to read: withholding the ask is not
    // withholding the record.
    expect((await screen.findAllByText("DE811907980"))[0]).toBeVisible();
    expect(screen.queryByRole("button", { name: /Check/ })).toBeNull();
  });

  // A profile-field read that has NOT answered says nothing about whether the
  // field has a row. Treating its empty stand-in as "no row yet" sends the
  // correction with no If-Match, and the server's patch is a locked
  // last-write-wins — so the reader overwrites a value they never saw, with no
  // version conflict to stop them. The row waits for the answer instead.
  it("refuses the edit until the sidecar read has actually answered", async () => {
    let releaseFields: ((value: Response) => void) | undefined;
    const held = new Promise<Response>((resolve) => {
      releaseFields = resolve;
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        if (url.pathname.endsWith("/profile-fields")) {
          return held;
        }
        if (url.pathname.endsWith("/me")) {
          return json(meFixture({ allow: { company: ["read", "update"] } }));
        }
        if (url.pathname.endsWith("/vat-check")) {
          return new Response(null, { status: 204 });
        }
        return json({});
      }),
    );
    const user = userEvent.setup();
    renderGrid(COMPANY);
    await user.click(
      await screen.findByRole("button", { name: "Edit More details" }),
    );

    // The address edits (it reads the company, which HAS answered); the VAT
    // number does not, because its own read has not.
    await screen.findByRole("dialog", {
      name: englishCopy["record.details.more"],
    });
    expect(screen.queryByRole("button", { name: "Change VAT ID" })).toBeNull();

    releaseFields?.(
      json({ data: [profileField("register_vat", "DE811907980")] }),
    );
    expect(
      await screen.findByRole("button", { name: "Change VAT ID" }),
    ).toBeTruthy();
  });

  it("reads back the VAT number the crawl already found", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(COMPANY, [
      profileField("register_vat", "DE811907980"),
      profileField("registered_address", "Kaiserdamm 1, 14057 Berlin"),
    ]);
    await openMoreDetails(user);

    expect(await screen.findByText("DE811907980")).toBeVisible();
    // The registered address is on the Profile tab, so the column stays the
    // design's three groups however much the crawl found.
    expect(screen.queryByText("Kaiserdamm 1, 14057 Berlin")).toBeNull();
  });

  it("opens the meeting a value was read from, from its evidence mark", async () => {
    const meetingId = "0190a7f2-0000-7000-8000-00000000a001";
    const openSource = vi.fn();
    stub([
      {
        ...profileField("register_vat", "DE811907980"),
        source: "meeting",
        captured_by: "system:meeting-profile",
        source_activity_id: meetingId,
        source_occurred_at: "2026-11-12T09:00:00Z",
      },
    ]);
    renderGrid(COMPANY, openSource);
    await userEvent.click(
      await screen.findByRole("button", { name: /came from/ }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: /^From a meeting on/ }),
    );
    expect(openSource).toHaveBeenCalledWith(meetingId);
  });

  it("states a typed VAT number through the profile-field correction", async () => {
    const user = userEvent.setup();
    const calls = await renderSettledGrid(COMPANY);

    await openVatEditor(user);
    await user.type(vatBox(), "DE811907980");
    await user.keyboard("{Enter}");

    // The endpoint matters as much as the value: this is the write that queues
    // the VAT consultation, and PATCH /companies/{id} would not.
    const written = await waitFor(() => {
      const call = calls.find((one) => one.method === "PATCH");
      expect(call).toBeDefined();
      return call;
    });
    expect(written?.pathname).toBe(
      "/v1/companies/o-1/profile-fields/register_vat",
    );
    expect(JSON.parse(written?.body ?? "{}")).toEqual({
      value: "DE811907980",
    });
    // Nothing to pin: this write CREATES the row, so there is no earlier state
    // another editor could be overwriting.
    expect(written?.ifMatch).toBeNull();
  });

  it("pins the row when correcting a value somebody already stated", async () => {
    const user = userEvent.setup();
    const calls = await renderSettledGrid(COMPANY, [
      profileField("register_vat", "DE111111111"),
    ]);
    await screen.findByText("DE111111111");

    await openVatEditor(user);
    await user.clear(vatBox());
    await user.type(vatBox(), "DE811907980");
    await user.keyboard("{Enter}");

    // Two contacts correcting the same number: unpinned, the second silently
    // replaces a change its author never saw.
    const written = await waitFor(() => {
      const call = calls.find((one) => one.method === "PATCH");
      expect(call).toBeDefined();
      return call;
    });
    expect(written?.ifMatch).toBe("4");
  });

  it("pins the version the dialog opened on, not one a refetch brought in", async () => {
    const user = userEvent.setup();
    const served = [profileField("register_vat", "DE111111111")];
    const calls = stub(served);
    const client = renderGrid(COMPANY);
    await screen.findByRole("button", { name: "Edit More details" });
    await openVatEditor(user);

    served[0] = { ...served[0], version: 5 };
    await act(() => client.refetchQueries());
    await user.clear(vatBox());
    await user.type(vatBox(), "DE811907980");
    await user.keyboard("{Enter}");

    const written = await waitFor(() => {
      const call = calls.find((one) => one.method === "PATCH");
      expect(call).toBeDefined();
      return call;
    });
    expect(written?.ifMatch).toBe("4");
  });

  // Clearing a stated value is the reader asking to unsay it, and the
  // correction path has no delete — it writes a value or it refuses. The
  // server's own `minLength: 1` is what refuses, so the reader is told rather
  // than left looking at a field that silently kept its old value.
  it("shows the refusal when a stated value is cleared", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(
      COMPANY,
      [profileField("register_vat", "DE811907980")],
      {
        patch: () =>
          new Response(
            JSON.stringify({
              type: "about:blank",
              title: "Validation failed",
              status: 422,
              detail: "value must be at least 1 character",
            }),
            {
              status: 422,
              headers: { "content-type": "application/problem+json" },
            },
          ),
      },
    );
    await screen.findByText("DE811907980");

    await openVatEditor(user);
    await user.clear(vatBox());
    await user.keyboard("{Enter}");

    expect(
      await screen.findByText("value must be at least 1 character"),
    ).toBeVisible();
    // The refused write left the claim standing, so the draft is still there to
    // correct rather than the row having gone blank under the reader.
    expect(vatBox()).toBeVisible();
  });

  it.each([
    { is_anchor: true, refetched: true },
    { is_anchor: false, refetched: false },
  ])(
    "reads /me again after a stated field only when is_anchor is $is_anchor",
    async ({ is_anchor, refetched }) => {
      const user = userEvent.setup();
      const calls = await renderSettledGrid({ ...COMPANY, is_anchor });
      const reads = () => calls.filter((one) => one.pathname === "/v1/me");
      const before = reads().length;

      await openVatEditor(user);
      await user.type(vatBox(), "DE1");
      await user.keyboard("{Enter}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

      expect(reads().length > before).toBe(refetched);
    },
  );
});

describe("the grouped postal address", () => {
  it("keeps the six parts in More details' one editor even when the address is empty", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(COMPANY);
    await user.click(screen.getByRole("button", { name: "Edit More details" }));
    const address = await screen.findByRole("dialog", {
      name: englishCopy["record.details.more"],
    });
    for (const label of PART_LABELS)
      expect(within(address).getByLabelText(new RegExp(label))).toBeVisible();
  });
  it("opens with all existing address parts", async () => {
    const user = userEvent.setup();
    await renderSettledGrid(COMPANY_WITH_CITY);
    await user.click(screen.getByRole("button", { name: "Edit More details" }));
    const address = await screen.findByRole("dialog", {
      name: englishCopy["record.details.more"],
    });
    expect(within(address).getByDisplayValue("Berlin")).toBeVisible();
    for (const label of PART_LABELS)
      expect(within(address).getByLabelText(new RegExp(label))).toBeVisible();
  });
});

// A wrong industry or size band can be removed, not only replaced. The dialog
// offers "Not set" as the New company form does, and the write clears it.
describe("a choice that may be cleared", () => {
  it.each([
    ["Industry", "industry"],
    ["Company size", "size_band"],
  ])("clears %s to null", async (label, key) => {
    const user = userEvent.setup();
    const calls = await renderSettledGrid({ ...COMPANY, size_band: "11-50" });

    await user.click(screen.getByRole("button", { name: "Edit About" }));
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: label }),
      "Not set",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));

    const written = await waitFor(() => {
      const call = calls.find((one) => one.method === "PATCH");
      expect(call).toBeDefined();
      return call;
    });
    expect(JSON.parse(written?.body ?? "{}")).toMatchObject({ [key]: null });
  });
});

describe("the flow a caller opens from its own control", () => {
  function Flow({ multiline }: Readonly<{ multiline?: boolean }>) {
    const flow = useSidecarFieldFlow({
      companyId: "o-1",
      anchor: false,
      fields: [profileField("icp", "City fleets.\nHaulage companies.")],
      fieldsLoaded: true,
      field: "icp",
      label: "Buyer",
      canEdit: true,
      multiline,
    });
    return (
      <>
        <button type="button" onClick={flow.open}>
          Open it
        </button>
        {flow.element}
      </>
    );
  }

  async function openFlow(
    multiline?: boolean,
    client = new QueryClient(),
    answers: Parameters<typeof stub>[1] = {},
  ) {
    const user = userEvent.setup();
    const calls = stub([], answers);
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <Flow multiline={multiline} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("button", { name: "Open it" }));
    return { user, calls, box: await screen.findByRole("textbox") };
  }

  it("edits a paragraph when asked to, and pins the row it opened on", async () => {
    const { user, calls, box } = await openFlow(true);
    expect(box.tagName).toBe("TEXTAREA");
    expect(box).toHaveValue("City fleets.\nHaulage companies.");
    await user.type(box, "{Enter}Ports.");
    await user.click(
      screen.getByRole("button", { name: englishCopy["record.save"] }),
    );
    const written = await waitFor(() => {
      const call = calls.find((one) => one.method === "PATCH");
      expect(call).toBeDefined();
      return call;
    });
    expect(JSON.parse(written?.body ?? "{}")).toEqual({
      value: "City fleets.\nHaulage companies.\nPorts.",
    });
    expect(written?.ifMatch).toContain("4");
  });

  it("keeps a refused draft, and reads the fields again once the dialog closes", async () => {
    const client = new QueryClient();
    client.setQueryData(["company-profile-fields", "o-1"], []);
    const { user, box } = await openFlow(true, client, {
      patch: () => jsonResponse({ code: "version_skew", status: 409 }, 409),
    });
    await user.type(box, "Ports.");
    await user.click(
      screen.getByRole("button", { name: englishCopy["record.save"] }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      englishCopy["common.versionSkew"],
    );
    const stale = () =>
      client.getQueryState(["company-profile-fields", "o-1"])?.isInvalidated;
    expect(stale()).toBe(false);
    expect(box).toHaveValue("City fleets.\nHaulage companies.Ports.");

    await user.click(
      screen.getByRole("button", { name: englishCopy["create.cancel"] }),
    );
    await waitFor(() => expect(stale()).toBe(true));
  });

  it("stays one line for a caller that asks for nothing", async () => {
    const { box } = await openFlow();
    expect(box.tagName).toBe("INPUT");
  });
});

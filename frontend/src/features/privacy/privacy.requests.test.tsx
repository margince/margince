// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  renderHook,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider, useT } from "../../i18n";
import { en } from "../../i18n/en";
import { ConnectivityError } from "../../lib/connectivity";
import { meFixture } from "../../testing/mefixture";
import { RequestsPanel } from "../settings/settings.privacy";
import { answerText } from "./privacy.answer";
import { type DataSubjectRequest, DsrDetail } from "./privacy.requests";

const NAMED: DataSubjectRequest = {
  id: "d1",
  kind: "erasure",
  subject_ref: "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  subject_label: "Lena Hoffmann",
  subject_kind: "contact",
  status: "in_progress",
  due_at: "2026-08-01T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-07-01T00:00:00Z",
  updated_at: "2026-07-02T09:00:00.123456Z",
};

// A newer copy of a request, after a colleague's save.
const LATER = "2026-07-02T09:05:00.654321Z";

const HIDDEN: DataSubjectRequest = {
  ...NAMED,
  id: "d2",
  subject_ref: "9c1e8a10-0000-4000-8000-00000000c0de",
  subject_label: null,
  subject_kind: null,
  status: "open",
};

const EXTERNAL: DataSubjectRequest = {
  ...NAMED,
  id: "d3",
  kind: "rectify",
  subject_ref: "partner-ref-0042@acme.test",
  subject_label: null,
  status: "rejected",
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type Patched = { path: string; body: unknown };

function stub(
  create?: () => Response,
  patched: Patched[] = [],
  answer: () => Response | Promise<Response> = () => json(NAMED),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(request ? request.url : String(input), "http://t");
      const method = request?.method ?? init?.method ?? "GET";
      if (method === "PATCH") {
        const body: unknown = request
          ? await request.json()
          : JSON.parse(String(init?.body));
        patched.push({ path: url.pathname, body });
        return answer();
      }
      if (url.pathname.endsWith("/users")) {
        return json({
          data: [
            {
              id: "u-1",
              email: "anna@acme.test",
              display_name: "Anna Weber",
              status: "active",
              is_agent: false,
            },
          ],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (url.pathname.endsWith("/me")) {
        return json(
          meFixture({
            roles: ["admin"],
            allow: {
              privacy_request: ["read", "update"],
              contact: ["update"],
            },
          }),
        );
      }
      if (url.pathname.endsWith("/data-subject-requests/deadline")) {
        return json({ due_at: "2026-10-30T12:00:00Z", rule: "gdpr" });
      }
      if (url.pathname.endsWith("/data-subject-requests")) {
        if (method === "POST" && create) {
          return create();
        }
        return json({
          data: [NAMED, HIDDEN, EXTERNAL],
          page: { next_cursor: null, has_more: false },
        });
      }
      return json({ data: [], page: { next_cursor: null, has_more: false } });
    }),
  );
}

function render(ui: ReactNode = <RequestsPanel />) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function renderDrawer(dsr: DataSubjectRequest) {
  return render(
    <DsrDetail
      dsr={dsr}
      titleId="dsr-title"
      nowMs={Date.parse("2026-07-15T00:00:00Z")}
      onClose={() => {}}
      onFulfilErasure={() => {}}
    />,
  );
}

// The subject's value in the drawer's fact list.
async function subjectFact(): Promise<HTMLElement> {
  const term = await screen.findByText(en["privacy.subject"], {
    selector: "dt",
  });
  const value = term.nextElementSibling;
  if (!(value instanceof HTMLElement)) throw new Error("no subject value");
  return value;
}

beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the subject-request table", () => {
  it("names a resolved subject, withholds a hidden one, and keeps an external one as written", async () => {
    stub();
    render();

    expect(
      await screen.findByRole("button", { name: "Lena Hoffmann" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["notice.recordUnavailable"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "partner-ref-0042@acme.test" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(HIDDEN.subject_ref)).toBeNull();
  });

  it("reads kinds and statuses in words, the filter included", async () => {
    stub();
    render();

    const row = (await screen.findByText("Lena Hoffmann")).closest("tr");
    if (!(row instanceof HTMLElement)) throw new Error("no row");
    expect(
      within(row).getByText(en["privacy.kindErasure"]),
    ).toBeInTheDocument();
    expect(
      within(row).getByText(en["privacy.statusInProgress"]),
    ).toBeInTheDocument();
    const filter = screen.getByRole("group", {
      name: en["privacy.facetLabel"],
    });
    expect(
      within(filter).getByRole("button", { name: en["privacy.statusOpen"] }),
    ).toBeInTheDocument();
    expect(within(filter).queryByText("in progress")).toBeNull();
  });

  it("says on Open request that the subject is required, and sends nothing", async () => {
    const create = vi.fn(() => json(NAMED, 201));
    stub(create);
    render();

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: en["privacy.newRequest"] }),
    );
    const dialog = await screen.findByRole("dialog");
    await pickOption(
      user,
      within(dialog).getByLabelText(en["privacy.kind"]),
      en["privacy.kindRectify"],
    );
    await user.click(
      within(dialog).getByRole("button", { name: en["privacy.openRequest"] }),
    );

    expect(
      within(dialog).getByText(`${en["privacy.subjectRef"]} is required.`),
    ).toBeInTheDocument();
    expect(document.activeElement).toBe(
      within(dialog).getByLabelText(`${en["privacy.subjectRef"]} *`),
    );
    expect(create).not.toHaveBeenCalled();
  });

  it("keeps Enter in the contact search from submitting the form", async () => {
    const create = vi.fn(() => json(NAMED, 201));
    stub(create);
    const base = globalThis.fetch;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request = input instanceof Request ? input : null;
        const url = new URL(request ? request.url : String(input), "http://t");
        if (url.pathname.endsWith("/contacts")) {
          return json({
            data: [{ id: "c-anna", full_name: "Anna Weber" }],
            page: { next_cursor: null, has_more: false },
          });
        }
        return base(input, init);
      }),
    );
    render();

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: en["privacy.newRequest"] }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await pickOption(
      user,
      dialog.getByLabelText(en["privacy.kind"]),
      en["privacy.kindErasure"],
    );
    const search = await dialog.findByRole("searchbox", { name: "Contact" });
    await user.type(search, "anna");
    await user.click(await dialog.findByRole("button", { name: "Anna Weber" }));
    await user.type(search, "ben");

    const enter = new KeyboardEvent("keydown", {
      key: "Enter",
      bubbles: true,
      cancelable: true,
    });
    expect(search.dispatchEvent(enter)).toBe(false);
    expect(create).not.toHaveBeenCalled();
  });

  it("puts a refused due date beside its field", async () => {
    stub(() =>
      json(
        {
          title: "Unprocessable Entity",
          status: 422,
          code: "validation_error",
          details: {
            errors: [
              { field: "due_at", code: "required", message: "required" },
            ],
          },
        },
        422,
      ),
    );
    render();

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: en["privacy.newRequest"] }),
    );
    const dialog = await screen.findByRole("dialog");
    await pickOption(
      user,
      within(dialog).getByLabelText(en["privacy.kind"]),
      en["privacy.kindRectify"],
    );
    await user.type(
      within(dialog).getByLabelText(`${en["privacy.subjectRef"]} *`),
      "anna@acme.test",
    );
    await within(dialog).findByText(en["jurisdiction.rule.gdpr"], {
      exact: false,
    });
    await user.type(
      within(dialog).getByLabelText(en["privacy.receivedAt"]),
      "2026-09-01",
    );
    const due = within(dialog).getByLabelText(en["privacy.earlierDue"]);
    await user.type(due, "2026-09-30");
    await user.click(
      within(dialog).getByRole("button", { name: en["privacy.openRequest"] }),
    );

    expect(
      await within(dialog).findByText(/choose a date before/i),
    ).toBeInTheDocument();
    expect(due).toHaveAttribute("aria-invalid", "true");
  });
});

describe("the subject-request drawer", () => {
  it("links a contact subject to the contact", async () => {
    stub();
    renderDrawer(NAMED);

    const link = within(await subjectFact()).getByRole("link", {
      name: "Lena Hoffmann",
    });
    expect(link).toHaveAttribute(
      "href",
      `/r/contacts/${NAMED.subject_ref}#/contacts/${NAMED.subject_ref}`,
    );
  });

  it("links a lead subject to the lead, never to a contact of the same id", async () => {
    stub();
    renderDrawer({
      ...NAMED,
      subject_label: "Jonas Berg",
      subject_kind: "lead",
    });

    const link = within(await subjectFact()).getByRole("link", {
      name: "Jonas Berg",
    });
    expect(link).toHaveAttribute("href", `/#/leads/${NAMED.subject_ref}`);
  });

  it("names an unresolved subject neutrally and links nowhere", async () => {
    stub();
    renderDrawer(HIDDEN);

    const value = await subjectFact();
    expect(value).toHaveTextContent(en["notice.recordUnavailable"]);
    expect(within(value).queryByRole("link")).toBeNull();
    expect(screen.queryByText(HIDDEN.subject_ref)).toBeNull();
  });

  it("hands a request back to nobody as a null assignee", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    renderDrawer({ ...NAMED, assignee_id: "u-1" });

    const user = userEvent.setup();
    const picker = await screen.findByRole("combobox", {
      name: en["privacy.assignee"],
    });
    await within(picker).findByText("Anna Weber");
    await pickOption(user, picker, en["notice.unassigned"]);

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]).toEqual({
      path: `/v1/data-subject-requests/${NAMED.id}`,
      body: { assignee_id: null, expected_updated_at: NAMED.updated_at },
    });
  });
});

it("shows the retained proof on a closed request", async () => {
  stub();
  renderDrawer({
    ...NAMED,
    status: "fulfilled",
    proof: {
      request_number: "DSR-2026-0042",
      request_kind: "erasure",
      result: "fulfilled",
      identity_check: "id_document",
      requester_email: "subject@demo.test",
      received_at: "2026-07-01T00:00:00Z",
      answered_at: "2026-07-12T10:00:00Z",
      keep_until: "2030-01-01T00:00:00Z",
      erased_counts: { contact: 1, activity: 2 },
      erased_counts_known: true,
      erased_uncounted: [],
    },
  });
  expect(await screen.findByText("DSR-2026-0042")).toBeVisible();
  expect(screen.getByText("subject@demo.test")).toBeVisible();
  expect(screen.getByText(en["privacy.proofErasureChanges"])).toBeVisible();
});

it("counts no erasure changes on a fulfilled access request", async () => {
  stub();
  renderDrawer({
    ...NAMED,
    kind: "access",
    status: "fulfilled",
    proof: {
      request_number: "DSR-2026-0043",
      request_kind: "access",
      result: "fulfilled",
      identity_check: "id_document",
      requester_email: "subject@demo.test",
      received_at: "2026-07-01T00:00:00Z",
      answered_at: "2026-07-12T10:00:00Z",
      keep_until: "2030-01-01T00:00:00Z",
      erased_counts: {},
      erased_counts_known: true,
      erased_uncounted: [],
    },
  });
  expect(await screen.findByText("DSR-2026-0043")).toBeVisible();
  expect(screen.queryByText(en["privacy.proofErasureChanges"])).toBeNull();
});

it("prefills the identity check for a request opened through its confirm link", async () => {
  stub();
  renderDrawer({ ...NAMED, kind: "access", identity_verified: true });
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["privacy.fulfil"] }),
  );
  expect(
    screen.getByRole("combobox", { name: en["privacy.identityCheck"] })
      .textContent,
  ).toContain(en["privacy.identityCheck.confirm_link"]);
});

// A refetch can bring the request back retired while its drawer is open. The
// answer drafted before then may name who asked, so no later write carries it.
describe("a request retired while its drawer is open", () => {
  const DRAFTED: DataSubjectRequest = {
    ...NAMED,
    kind: "access",
    status: "open",
    resolution: "Sent the package to Lena Hoffmann.",
    identity_verified: true,
  };
  const RETIRED: DataSubjectRequest = {
    ...DRAFTED,
    subject_ref: "erased+d1",
    subject_label: null,
    subject_kind: null,
    subject_erased: true,
    resolution: "erased",
    resolution_removed: true,
  };

  function renderRetiring(first: DataSubjectRequest = DRAFTED) {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const drawer = (dsr: DataSubjectRequest) => (
      <DsrDetail
        dsr={dsr}
        titleId="dsr-title"
        nowMs={Date.parse("2026-07-15T00:00:00Z")}
        onClose={() => {}}
        onFulfilErasure={() => {}}
      />
    );
    const view = rtlRender(drawer(first), {
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>
          <LocaleProvider initial="en">{children}</LocaleProvider>
        </QueryClientProvider>
      ),
    });
    return (next: DataSubjectRequest = RETIRED) => view.rerender(drawer(next));
  }

  async function answerBox() {
    return screen.findByRole("textbox", { name: en["privacy.resolution"] });
  }

  // Mutation: keep the draft across the retirement and the old answer is sent.
  it("sends no answer drafted before the retirement", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const user = userEvent.setup();
    const retire = renderRetiring();
    expect(await answerBox()).toHaveValue(DRAFTED.resolution);

    retire();
    expect(await answerBox()).toHaveValue("");
    await user.click(
      await screen.findByRole("button", { name: en["privacy.inProgress"] }),
    );

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      expected_updated_at: NAMED.updated_at,
    });
  });

  it("sends an answer typed after the retirement", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const retire = renderRetiring();
    await answerBox();

    retire();
    const user = userEvent.setup();
    await user.type(await answerBox(), "Nothing left to send.");
    await user.click(
      await screen.findByRole("button", { name: en["privacy.inProgress"] }),
    );

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      resolution: "Nothing left to send.",
      expected_updated_at: NAMED.updated_at,
    });
  });

  // Mutation: reset only the answer and the address typed before is sent.
  it("sends no requester address typed before the retirement", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const retire = renderRetiring();
    const user = userEvent.setup();
    await user.type(
      await screen.findByRole("textbox", {
        name: en["privacy.requesterEmail"],
      }),
      "lena.hoffmann@example.com",
    );

    retire();
    await user.type(await answerBox(), "Nothing left to send.");
    await user.click(
      await screen.findByRole("button", { name: en["privacy.fulfil"] }),
    );

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).not.toHaveProperty("requester_email");
  });

  // A case with no answer yet keeps none through the retirement. The flag on the
  // subject is then what tells the drawer that a typed draft went stale.
  //
  // Mutation: reset only on a changed answer and the typed draft is sent.
  it("sends no draft typed on an unanswered case before the retirement", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRetiring({ ...DRAFTED, resolution: null });
    const user = userEvent.setup();
    await user.type(await answerBox(), "Sent the package to Lena Hoffmann.");

    refresh({ ...RETIRED, resolution: null, resolution_removed: false });
    expect(await answerBox()).toHaveValue("");
    await user.click(
      await screen.findByRole("button", { name: en["privacy.inProgress"] }),
    );

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      expected_updated_at: NAMED.updated_at,
    });
  });

  // Another officer answers the retired case. Their answer, never the one drafted
  // before the retirement, fills the box, whether or not this drawer saw the
  // retirement first.
  //
  // Mutation: keep the draft once the flag clears and the old answer is sent.
  it.each([
    ["after the retirement was seen", [RETIRED]],
    ["when the first refresh already holds it", []],
  ])("shows a newer answer %s", async (_case, before) => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const user = userEvent.setup();
    const refresh = renderRetiring();
    await answerBox();

    for (const dsr of before) refresh(dsr);
    refresh({
      ...RETIRED,
      resolution: "Nothing held.",
      resolution_removed: false,
    });
    expect(await answerBox()).toHaveValue("Nothing held.");
    await user.click(
      await screen.findByRole("button", { name: en["privacy.inProgress"] }),
    );

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      resolution: "Nothing held.",
      expected_updated_at: NAMED.updated_at,
    });
  });
});

// A colleague saves an answer while this drawer holds a typed one. The typed
// answer stays, and nothing is sent until the officer picks one of the two.
describe("a colleague's answer saved while a draft is open", () => {
  const ANSWERED: DataSubjectRequest = {
    ...NAMED,
    kind: "access",
    status: "open",
    resolution: "Sent the package.",
    identity_verified: true,
  };

  function renderRefreshing(first: DataSubjectRequest = ANSWERED) {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const drawer = (dsr: DataSubjectRequest) => (
      <DsrDetail
        dsr={dsr}
        titleId="dsr-title"
        nowMs={Date.parse("2026-07-15T00:00:00Z")}
        onClose={() => {}}
        onFulfilErasure={() => {}}
      />
    );
    const view = rtlRender(drawer(first), {
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>
          <LocaleProvider initial="en">{children}</LocaleProvider>
        </QueryClientProvider>
      ),
    });
    return (next: DataSubjectRequest) => view.rerender(drawer(next));
  }

  const answerBox = () =>
    screen.findByRole("textbox", { name: en["privacy.resolution"] });
  const moveOn = () =>
    screen.findByRole("button", { name: en["privacy.inProgress"] });

  async function typeOver(
    text: string,
    user: ReturnType<typeof userEvent.setup> = userEvent.setup(),
  ) {
    await user.clear(await answerBox());
    await user.type(await answerBox(), text);
    return user;
  }

  it("keeps the typed answer, names the saved one, and holds the move", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    await typeOver("Mine.");

    refresh({ ...ANSWERED, resolution: "Theirs." });

    expect(await answerBox()).toHaveValue("Mine.");
    const notice = await screen.findByRole("status");
    expect(notice).toHaveTextContent(en["privacy.answerSavedMeanwhile"]);
    expect(notice).toHaveTextContent("Theirs.");
    expect(await moveOn()).toBeDisabled();
  });

  it.each([
    ["privacy.answerUseSaved", "Theirs."],
    ["privacy.answerKeepMine", "Mine."],
  ] as const)("sends the answer %s picks", async (verb, sent) => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = await typeOver("Mine.");
    refresh({ ...ANSWERED, resolution: "Theirs." });

    await user.click(await screen.findByRole("button", { name: en[verb] }));
    expect(await answerBox()).toHaveValue(sent);
    expect(screen.queryByRole("status")).toBeNull();
    await user.click(await moveOn());

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toEqual({
      status: "in_progress",
      resolution: sent,
      expected_updated_at: NAMED.updated_at,
    });
  });

  // The colleague saved before this drawer refreshed, so only the server knows.
  it("keeps the typed answer when the server refuses a save from an older copy", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched, () =>
      json({ status: 409, code: "version_skew", title: "Conflict" }, 409),
    );
    renderRefreshing();
    const user = await typeOver("Mine.");
    await user.click(await moveOn());

    expect(await screen.findByText(en["privacy.movedOn"])).toBeVisible();
    expect(patched[0]?.body).toMatchObject({
      resolution: "Mine.",
      expected_updated_at: ANSWERED.updated_at,
    });
    expect(await answerBox()).toHaveValue("Mine.");
  });

  it("names the refreshed copy's revision on the next save", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    await answerBox();

    refresh({ ...ANSWERED, updated_at: LATER });
    await userEvent.setup().click(await moveOn());

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toMatchObject({ expected_updated_at: LATER });
  });

  it("takes the saved answer into a box nobody typed in, with no notice", async () => {
    stub();
    const refresh = renderRefreshing();
    await answerBox();

    refresh({ ...ANSWERED, resolution: "Theirs." });

    expect(await answerBox()).toHaveValue("Theirs.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // The officer saves, types on before the refresh, and their own saved answer
  // comes back: no colleague saved it, so no notice is raised.
  //
  // Mutation: forget what this drawer sent and the notice names a colleague.
  it("raises no notice for its own save when the officer typed on", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = await typeOver("Mine.");
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.type(await answerBox(), " More.");

    refresh({ ...ANSWERED, status: "in_progress", resolution: "Mine." });

    expect(await answerBox()).toHaveValue("Mine. More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // A save the server refused for good is not this drawer's. A colleague who
  // then saves the same words still raises the notice over the newer draft. A
  // 5xx or a lost connection may follow a save that landed, so it still counts.
  //
  // Mutation: keep the marker after a refusal and the notice is suppressed.
  it.each([
    ["refused", true, () => json({ title: "Forbidden", status: 403 }, 403)],
    [
      "refused as made from an older copy",
      true,
      () => json({ status: 409, code: "version_skew", title: "Conflict" }, 409),
    ],
    [
      "answered 500",
      false,
      () => json({ title: "Server error", status: 500 }, 500),
    ],
    ["lost on the way", false, () => Promise.reject(new TypeError("network"))],
    [
      "never sent from an offline device",
      true,
      () =>
        Promise.reject(
          new ConnectivityError(
            "offline",
            new Request("http://t/data-subject-requests/x", {
              method: "PATCH",
            }),
            new TypeError("offline"),
            true,
          ),
        ),
    ],
  ] as const)(
    "after a save %s, a colleague's same answer raises the notice: %s",
    async (_, notice, answerPatch) => {
      const patched: Patched[] = [];
      stub(undefined, patched, answerPatch);
      const refresh = renderRefreshing();
      const user = await typeOver("Mine.");
      await user.click(await moveOn());
      await waitFor(() => expect(patched).toHaveLength(1));
      await user.type(await answerBox(), " More.");

      refresh({ ...ANSWERED, resolution: "Mine." });

      expect(await answerBox()).toHaveValue("Mine. More.");
      if (notice) {
        expect(await screen.findByRole("status")).toHaveTextContent(
          en["privacy.answerSavedMeanwhile"],
        );
      } else {
        expect(screen.queryByRole("status")).toBeNull();
      }
    },
  );

  // A refused save that sent no answer clears no marker. An earlier save whose
  // outcome is unknown keeps its marker, so its answer coming back is ours.
  //
  // Mutation: clear the marker on any refusal and the notice names a colleague.
  it("keeps an earlier unknown save's marker when a later save is refused", async () => {
    const patched: Patched[] = [];
    const answers = [
      () => Promise.reject(new TypeError("network")),
      () => json({ title: "Forbidden", status: 403 }, 403),
    ];
    stub(undefined, patched, () =>
      (answers[patched.length - 1] ?? answers[1])(),
    );
    const refresh = renderRefreshing();
    const user = await typeOver("Mine.");
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.clear(await answerBox());
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(2));
    await user.type(await answerBox(), "Mine. More.");

    refresh({ ...ANSWERED, resolution: "Mine." });

    expect(await answerBox()).toHaveValue("Mine. More.");
    expect(screen.queryByRole("status")).toBeNull();
  });

  // A move with an empty answer saves no answer, so a colleague who then clears
  // theirs is no save of this drawer's.
  //
  // Mutation: record the empty answer as sent and the notice is suppressed.
  it("counts a move with no answer as no save of its own", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    await user.clear(await answerBox());
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await user.type(await answerBox(), "Mine.");

    refresh({ ...ANSWERED, status: "in_progress", resolution: null });

    expect(await screen.findByRole("status")).toHaveTextContent(
      en["privacy.answerSavedMeanwhile"],
    );
  });

  // A move that keeps the held answer saves nothing new. A colleague who later
  // puts that answer back is still a colleague.
  //
  // Mutation: record the unchanged answer as sent and the notice goes away.
  it("counts a move that keeps the held answer as no save of its own", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    const refresh = renderRefreshing();
    const user = userEvent.setup();
    await user.click(await moveOn());
    await waitFor(() => expect(patched).toHaveLength(1));
    await typeOver("Mine.", user);
    refresh({ ...ANSWERED, status: "in_progress", resolution: "Theirs." });
    expect(await screen.findByRole("status")).toBeVisible();

    refresh({
      ...ANSWERED,
      status: "in_progress",
      resolution: ANSWERED.resolution,
    });

    expect(await screen.findByRole("status")).toHaveTextContent(
      en["privacy.answerSavedMeanwhile"],
    );
  });

  // This drawer's own save comes back as the held answer, trimmed by the send,
  // and the officer may go on editing it.
  it("raises no notice when the saved answer is the typed one, nor after it", async () => {
    stub();
    const refresh = renderRefreshing();
    const user = await typeOver("Mine. ");

    refresh({ ...ANSWERED, resolution: "Mine." });
    expect(await answerBox()).toHaveValue("Mine. ");
    await typeOver("Mine, edited.", user);

    expect(screen.queryByRole("status")).toBeNull();
    expect(await moveOn()).toBeEnabled();
  });
});

describe("closing a request with the requester's address", () => {
  const ACCESS: DataSubjectRequest = {
    ...NAMED,
    kind: "access",
    identity_verified: true,
  };
  const notEmail = `Enter an email address for ${en["privacy.requesterEmail"]}.`;

  async function closeWith(address: string) {
    const user = userEvent.setup();
    await user.type(
      await screen.findByRole("textbox", { name: en["privacy.resolution"] }),
      "Sent the export.",
    );
    const email = screen.getByRole("textbox", {
      name: en["privacy.requesterEmail"],
    });
    await user.type(email, address);
    await user.click(
      screen.getByRole("button", { name: en["privacy.fulfil"] }),
    );
    return { user, email };
  }

  it("refuses an address that is not one on its field, before sending", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    renderDrawer(ACCESS);

    const { user, email } = await closeWith("not-an-email");

    expect(await screen.findByText(notEmail)).toBeVisible();
    expect(email).toHaveAttribute("aria-invalid", "true");
    await waitFor(() => expect(email).toHaveFocus());
    expect(patched).toHaveLength(0);

    await user.type(email, "@acme.test");
    expect(screen.queryByText(notEmail)).toBeNull();
    expect(email).not.toHaveAttribute("aria-invalid", "true");
  });

  it("sends an address the server takes, an apostrophe in it included", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched);
    renderDrawer(ACCESS);

    await closeWith("o'brien@example.com");

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]?.body).toMatchObject({
      requester_email: "o'brien@example.com",
    });
    expect(screen.queryByText(notEmail)).toBeNull();
  });

  it("puts the server's refusal of the address on its field, once", async () => {
    const patched: Patched[] = [];
    stub(undefined, patched, () =>
      json(
        {
          title: "Unprocessable Entity",
          status: 422,
          code: "validation_error",
          detail:
            "`requester_email` must be an email address but the value sent was not accepted",
          details: {
            errors: [
              {
                field: "requester_email",
                code: "email_malformed",
                message: "`requester_email` must be an email address",
              },
            ],
          },
        },
        422,
      ),
    );
    renderDrawer(ACCESS);

    const { email } = await closeWith("asker@acme.test");

    await waitFor(() => expect(patched).toHaveLength(1));
    expect(await screen.findAllByText(notEmail)).toHaveLength(1);
    expect(email).toHaveAttribute("aria-invalid", "true");
    expect(screen.queryByText(/requester_email/)).toBeNull();
  });
});

// Only a fulfilled erasure writes the fixed words; a rejection's answer is the
// officer's own, even when it reads "erased".
it("translates the fixed answer of a fulfilled erasure only", () => {
  const { result } = renderHook(() => useT(), {
    wrapper: ({ children }) => (
      <LocaleProvider initial="en">{children}</LocaleProvider>
    ),
  });
  const erasure = { ...NAMED, kind: "erasure" as const, resolution: "erased" };
  expect(answerText({ ...erasure, status: "fulfilled" }, result.current)).toBe(
    en["privacy.erasureAnswer.erased"],
  );
  expect(answerText({ ...erasure, status: "rejected" }, result.current)).toBe(
    "erased",
  );
});

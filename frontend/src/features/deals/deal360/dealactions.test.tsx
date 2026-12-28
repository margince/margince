/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { takesPress } from "../../../design-system/pressable";
import { ShellWindows } from "../../../testing/shellwindows";
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { SEARCH_DEBOUNCE_MS } from "../../../design-system/debouncedsearch";
import { armHoverIntent } from "../../../design-system/hoverintent-testing";
import { LocaleProvider } from "../../../i18n";
import { en } from "../../../i18n/en";
import { useShortcutDispatcher } from "../../../lib/shortcuts";
import { deal } from "../../../testing/brief.fixtures";
import { jsonResponse, stubWithSession } from "../../../testing/story-utils";
import { DealActions } from "./dealactions";

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function mount(
  allow: Parameters<typeof stubWithSession>[1],
  over: Partial<Deal> = {},
  extra: {
    refusedReasonId?: string;
    openStages?: Stage[];
    routes?: Parameters<typeof stubWithSession>[0];
  } = {},
) {
  stubWithSession(extra.routes ?? {}, allow);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ShellWindows>
          <DealActions
            deal={deal("d-1", "Fleet telematics rollout", {
              writable: true,
              ...over,
            })}
            openStages={extra.openStages ?? []}
            refusedReasonId={extra.refusedReasonId}
            onEditDetails={() => undefined}
          />
        </ShellWindows>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// A verb the reader cannot use is left out of the head: the View only chip
// says why once, for the whole record.
const ACTIVITY_VERBS = ["Email", en["log.title"], en["log.kindCall"]];

async function expectNoActivityVerbs() {
  await waitFor(() => {
    for (const name of ACTIVITY_VERBS) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
  });
}

// Filing an activity onto a deal adds to it, so a deal the reader may only
// read offers no Log.
it("offers no Log on a deal the reader may not write", async () => {
  mount({ activity: ["read", "create"], deal: ["read"] }, { writable: false });
  await expectNoActivityVerbs();
});

describe("the deal header's Email verb", () => {
  it("is left out with Log and Call without the activity grant", async () => {
    mount({ deal: ["read"] });
    await expectNoActivityVerbs();
  });

  it("is live with the activity grant", async () => {
    mount({ deal: ["read"], activity: ["create"] });

    const email = await screen.findByRole("button", { name: "Email" });
    await expect.poll(() => takesPress(email)).toBe(true);
  });
});

const meet = () =>
  screen.getByRole("button", {
    name: `${en["record.verb.meet"]}, ${en["scheduling.bookContact"]}`,
  });

describe("the deal header's Meet verb", () => {
  const grants: Parameters<typeof stubWithSession>[1] = {
    deal: ["read", "update"],
    activity: ["create"],
  };

  it("says why Meet is off on a deal with no company", async () => {
    mount(grants, { company_id: null });

    await waitFor(() =>
      expect(meet()).toHaveAccessibleDescription(en["deal.meetNeedsCompany"]),
    );
    expect(meet()).toHaveAttribute("aria-disabled", "true");
    const host = meet().closest(".icon-action");
    if (!(host instanceof HTMLElement)) {
      throw new Error("the Meet verb lost its tooltip host");
    }
    armHoverIntent();
    await userEvent.setup().hover(host);
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `${en["scheduling.bookContact"]}. ${en["deal.meetNeedsCompany"]}`,
    );
  });

  it("says the company is not shared, not missing, when it is withheld", async () => {
    mount(grants, { company_id: null, masked_fields: ["company_id"] });

    await waitFor(() =>
      expect(meet()).toHaveAccessibleDescription(
        en["deal.meetCompanyWithheld"],
      ),
    );
    expect(meet()).toHaveAttribute("aria-disabled", "true");
    expect(meet()).not.toHaveAccessibleDescription(en["deal.meetNeedsCompany"]);
  });

  it("offers Meet with no refusal on a deal with a company", async () => {
    mount(grants, { company_id: "01a02000-0000-7000-8000-000000000001" });

    await waitFor(() => expect(takesPress(meet())).toBe(true));
    expect(meet()).not.toHaveAccessibleDescription(en["deal.meetNeedsCompany"]);
  });

  // The picker waits for typing to stop, so the clock is the test's own.
  async function openMeet(attachable: boolean) {
    vi.useFakeTimers({ shouldAdvanceTime: true, advanceTimeDelta: 5 });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    mount(
      { ...grants, contact: ["read"] },
      { company_id: "01a02000-0000-7000-8000-000000000001" },
      {
        routes: {
          "GET /contacts": () =>
            jsonResponse({
              data: [
                { id: "c-ines", full_name: "Ines Brandt", attachable },
                { id: "c-inga", full_name: "Inga Brandt", attachable: false },
              ],
              page: { has_more: false, next_cursor: null },
            }),
        },
      },
    );
    await waitFor(() => expect(takesPress(meet())).toBe(true));
    await user.click(meet());
    settleSearch();
    return user;
  }
  const settleSearch = () =>
    act(() => {
      vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS);
    });

  it("lists the company's contacts this reader may book with, and no other", async () => {
    await openMeet(true);
    await screen.findByRole("option", { name: "Ines Brandt" });
    expect(screen.getAllByRole("option")).toHaveLength(1);
  });

  it("says so when the reader may book with none of them", async () => {
    const user = await openMeet(false);
    expect(await screen.findByText(en["scheduling.bookNobody"])).toBeVisible();
    expect(screen.queryByRole("option")).toBeNull();
    // A typed name that finds no one is about that name, not about them all.
    await user.type(screen.getByRole("combobox"), "Zoe");
    settleSearch();
    expect(await screen.findByText(en["scheduling.bookNoMatch"])).toBeVisible();
  });
});

describe("the deal's record keys", () => {
  const grants: Parameters<typeof stubWithSession>[1] = {
    deal: ["read", "update"],
    activity: ["create"],
  };

  async function mountLive() {
    renderHook(() => useShortcutDispatcher());
    mount(grants);
    const log = await screen.findByRole("button", { name: en["log.title"] });
    await waitFor(() => expect(takesPress(log)).toBe(true));
    return log;
  }

  it.each([
    ["n", en["log.title"]],
    ["t", en["log.addTask"]],
  ])("open on %s the drawer its verb opens: %s", async (key, verb) => {
    const user = userEvent.setup();
    await mountLive();

    await user.keyboard(key);
    const drawer = await screen.findByRole("dialog");
    expect(within(drawer).getByRole("heading", { name: verb })).toBeTruthy();
  });

  it("opens on M the composer the Email verb opens", async () => {
    const user = userEvent.setup();
    const log = await mountLive();
    expect(log).toHaveAttribute("aria-keyshortcuts", "n");
    expect(screen.getByRole("button", { name: "Email" })).toHaveAttribute(
      "aria-keyshortcuts",
      "m",
    );

    await user.keyboard("m");
    expect(
      await screen.findByRole("dialog", { name: en["compose.newEmail"] }),
    ).toBeTruthy();
  });

  it("does nothing without the activity grant", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    mount({ deal: ["read"] });
    await expectNoActivityVerbs();

    await user.keyboard("ntm");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

// The way back from an archive is on the page's band, beside the sentence
// that says the deal is archived. So the menu offers neither verb then.
describe("an archived deal's menu", () => {
  async function openMore() {
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: en["record.moreActions"] }),
    );
    await screen.findByRole("button", { name: en["record.copyLink"] });
  }

  it("offers neither Archive deal nor Restore deal on an archived deal", async () => {
    mount(
      { deal: ["read", "update", "delete"] },
      { archived_at: "2026-11-01T09:00:00Z", writable: false },
    );
    await openMore();

    expect(
      screen.queryByRole("button", { name: en["deal.archive"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["deal.restore"] }),
    ).toBeNull();
  });

  it("offers Archive deal, not Restore deal, on a live deal", async () => {
    mount(
      { deal: ["read", "update", "delete"] },
      { writable: true, archivable: true },
    );
    await openMore();

    expect(
      await screen.findByRole("button", { name: en["deal.archive"] }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["deal.restore"] }),
    ).toBeNull();
  });

  it("offers Merge deal on a live deal with an account, and not on an archived one", async () => {
    mount(
      { deal: ["read", "update", "delete"] },
      { writable: true, company_id: "c-1" },
    );
    await openMore();
    expect(
      await screen.findByRole("button", { name: en["merge.deal"] }),
    ).toBeTruthy();
    cleanup();

    mount(
      { deal: ["read", "update", "delete"] },
      {
        archived_at: "2026-11-01T09:00:00Z",
        writable: false,
        company_id: "c-1",
      },
    );
    await openMore();
    expect(screen.queryByRole("button", { name: en["merge.deal"] })).toBeNull();
  });

  it("offers no Merge deal on a deal with no account, which has nobody to merge with", async () => {
    mount(
      { deal: ["read", "update", "delete"] },
      { writable: true, company_id: undefined },
    );
    await openMore();
    expect(screen.queryByRole("button", { name: en["merge.deal"] })).toBeNull();
  });
});

describe("the deal header's overflow menu", () => {
  const grants: Parameters<typeof stubWithSession>[1] = {
    deal: ["read", "update"],
    activity: ["create"],
  };

  async function openOverflow() {
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: en["record.moreActions"] }),
    );
    await screen.findByRole("button", { name: en["record.copyLink"] });
    return user;
  }

  it("offers no Archive on a deal the server will not let the reader archive", async () => {
    mount(grants, { archivable: false });
    await openOverflow();

    expect(
      await screen.findByRole("button", { name: en["log.addTask"] }),
    ).toBeTruthy();
    expect(screen.queryByTestId("archive-record")).toBeNull();
  });

  it("points Reopen at the page's sentence on an archived deal", async () => {
    mount(
      grants,
      { status: "won", archived_at: "2026-09-01T00:00:00Z" },
      { refusedReasonId: "deal-archived" },
    );
    await openOverflow();

    const reopen = await screen.findByRole("button", {
      name: en["deal.reopen"],
    });
    await waitFor(() =>
      expect(reopen).toHaveAttribute("aria-disabled", "true"),
    );
    expect(reopen).toHaveAttribute("aria-describedby", "deal-archived");
  });

  it("offers Reopen and a live Archive on a closed deal", async () => {
    mount(grants, { status: "lost", archivable: true });
    await openOverflow();

    expect(
      await screen.findByRole("button", { name: en["deal.reopen"] }),
    ).toBeVisible();
    expect(
      takesPress(screen.getByRole("button", { name: en["deal.archive"] })),
    ).toBe(true);
  });

  it("leaves a read-only deal only its link", async () => {
    mount(grants, { status: "lost", writable: false });
    await openOverflow();

    // Copying a link changes nothing, so a reader who may only read keeps it.
    expect(
      takesPress(screen.getByRole("button", { name: en["record.copyLink"] })),
    ).toBe(true);
    for (const name of [
      en["log.addTask"],
      en["deal.reopen"],
      en["deal.archive"],
      en["deal.editDetails"],
      en["record.share"],
      en["deal.card.changeCloseDate"],
    ]) {
      expect(screen.queryByRole("button", { name })).toBeNull();
    }
  });

  it("reopens a closed deal into the stage the reader picks", async () => {
    mount(
      grants,
      { status: "lost" },
      {
        openStages: [
          {
            id: "st-1",
            pipeline_id: "pl-1",
            name: "Qualified",
            position: 0,
            semantic: "open",
            win_probability: 20,
          },
        ],
      },
    );
    const user = await openOverflow();
    await user.click(
      await screen.findByRole("button", { name: en["deal.reopen"] }),
    );

    const dialog = await screen.findByRole("dialog", {
      name: en["deal.reopenPick"],
    });
    const stage = within(dialog).getByRole("button", { name: "Qualified" });
    await user.click(stage);
    expect(stage).toHaveAttribute("aria-pressed", "true");
    expect(
      takesPress(
        within(dialog).getByRole("button", { name: en["deal.reopen"] }),
      ),
    ).toBe(true);
  });
});

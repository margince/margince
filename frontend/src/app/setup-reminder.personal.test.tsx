// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { parseHash } from "../lib/router";
import { FIXTURE_TIMEZONE, meFixture } from "../testing/mefixture";
import {
  ignoreSearch,
  newClient,
  renderWith,
  stubPhoneViewport,
} from "../testing/shellharness";
import { TopBar } from "./topbar";

// The personal step every seat is asked: its language and its time zone, both
// answered on one Account card. A member invited to an existing workspace
// holds no connection or voice grant, so this is all the checklist asks of it.
// What Margince reads and writes stays one link away in the reminder's foot.

type Me = ReturnType<typeof meFixture>;

function seat(user: Partial<Me["user"]> = {}): Me {
  const me = meFixture({ roles: ["rep"], allow: {} });
  return { ...me, user: { ...me.user, ...user } };
}

function mount(me: Me) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("{}", { status: 404 })),
  );
  const client = newClient();
  client.setQueryData(["me"], me);
  return renderWith(
    client,
    <TopBar route={parseHash("#/deals")} onOpenSearch={ignoreSearch} />,
  );
}

const FINISH = new RegExp(englishCopy["setup.reminder.trigger"]);
const trigger = () => screen.findByRole("button", { name: FINISH });

async function openPanel(me: Me) {
  mount(me);
  const user = userEvent.setup();
  await user.click(await trigger());
  const panel = screen.getByRole("region", { name: FINISH });
  return { user, panel };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  window.location.hash = "";
});

describe("the personal setup step", () => {
  it("asks a member with no connection grant for its language and time zone only", async () => {
    const { panel } = await openPanel(seat());

    expect((await trigger()).textContent).toContain("0 of 1");
    const steps = within(panel).getAllByRole("listitem");
    expect(
      steps.map((step) => step.querySelector(".t-name")?.textContent),
    ).toMatchInlineSnapshot(`
      [
        "Choose language and time zone Still to do",
      ]
    `);
    expect(steps[0].getAttribute("aria-current")).toBe("step");
  });

  it("stays open until both the zone and the language are chosen", async () => {
    mount(seat({ timezone: FIXTURE_TIMEZONE, timezone_chosen: true }));
    expect((await trigger()).textContent).toContain("0 of 1");
    cleanup();

    mount(seat({ locale: "de" }));
    expect((await trigger()).textContent).toContain("0 of 1");
  });

  it("keeps a zone the browser guessed or an agent set as still to choose", async () => {
    mount(seat({ timezone_chosen: false, locale: "de" }));

    expect((await trigger()).textContent).toContain("0 of 1");
  });

  it("sends the step to the Account card that holds both", async () => {
    const { user, panel } = await openPanel(seat());

    await user.click(
      within(panel).getByRole("button", {
        name: englishCopy["setup.action.region"],
      }),
    );
    expect(window.location.hash).toBe(
      "#/settings/account?focus=account-language",
    );
  });

  it("explains what Margince reads and writes from the reminder's foot", async () => {
    const { user, panel } = await openPanel(seat());
    const link = within(panel).getByRole("button", {
      name: englishCopy["setup.permissions.title"],
    });

    await user.click(link);
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["setup.permissions.title"],
    });
    expect(within(dialog).getAllByRole("listitem")).toHaveLength(3);

    await user.click(within(dialog).getByRole("button", { name: "Got it" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    // Reading it finishes nothing: the count still waits on the real step.
    expect((await trigger()).textContent).toContain("0 of 1");
    expect(document.activeElement).toBe(link);
  });

  it("states no absolute the product breaks", async () => {
    const { user, panel } = await openPanel(seat());
    await user.click(
      within(panel).getByRole("button", {
        name: englishCopy["setup.permissions.title"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(dialog.textContent).not.toMatch(/\bonly\b|nothing is sent/i);
    expect(dialog.textContent).toContain("password resets");
  });

  it("adds no setup row to the wide account menu", async () => {
    mount(seat());
    await trigger();
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: /account$/i }));
    await screen.findByRole("menu", { name: "Account" });
    expect(screen.queryByRole("menuitem", { name: FINISH })).toBeNull();
  });

  it("stands down once the member chose a zone and a language", async () => {
    mount(seat({ timezone_chosen: true, locale: "vi" }));
    await vi.waitFor(() =>
      expect(screen.queryByRole("button", { name: FINISH })).toBeNull(),
    );
  });

  it("hides until the next sign-in for a member too", async () => {
    const { user, panel } = await openPanel(seat());

    await user.click(
      within(panel).getByRole("button", {
        name: englishCopy["setup.reminder.hide"],
      }),
    );

    expect(screen.queryByRole("button", { name: FINISH })).toBeNull();
  });

  it("opens the account menu's setup row on the card of the next personal step", async () => {
    stubPhoneViewport();
    mount(seat());
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /account$/i }));

    const row = await screen.findByRole("menuitem", { name: FINISH });
    expect(row.getAttribute("href")).toBe(
      "/#/settings/account?focus=account-language",
    );
  });
});

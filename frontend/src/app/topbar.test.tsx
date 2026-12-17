// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import {
  forgetListAddresses,
  rememberListAddress,
  rememberListOrder,
} from "../lib/listreturn";
import type { Route } from "../lib/router";
import { createShortcutDispatcher, useShortcutHandler } from "../lib/shortcuts";
import {
  ignoreSearch,
  newClient,
  render,
  renderWith,
  repSeeing,
  stubPhoneViewport,
  TWO_MARKS,
} from "../testing/shellharness";
import { TopBar } from "./topbar";

// The strip above every railed page: the search, then what is waiting and who
// is signed in. The account menu and the bell have suites of their own.

afterEach(() => {
  cleanup();
  window.location.hash = "";
  vi.unstubAllGlobals();
});

function renderTopBar(
  route: Route,
  extra: Readonly<{ onOpenSearch?: () => void }> = {},
) {
  return render(
    <TopBar route={route} onOpenSearch={extra.onOpenSearch ?? ignoreSearch} />,
  );
}

// AC-shell-7: ONE search affordance in the product, and it is this one. It is a
// button, not a field — it opens the palette and never accepts inline typing.
describe("Top bar search (AC-shell-7)", () => {
  it("opens the palette and never takes the query itself", async () => {
    const user = userEvent.setup();
    const onOpenSearch = vi.fn();
    const { container } = renderTopBar({ screen: "home" }, { onOpenSearch });

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["shell.searchEverything"],
      }),
    );
    expect(onOpenSearch).toHaveBeenCalledTimes(1);
    // A field here would be a second search that answers to nothing: the
    // palette owns the query, the bar only opens it.
    expect(within(container).queryByRole("textbox")).toBeNull();
  });

  it("is a button rather than the field it is styled as", () => {
    const { container } = renderTopBar({ screen: "home" });
    expect(container.querySelector(".topbar-search")?.tagName).toBe("BUTTON");
  });

  // The shortcut cap is a hint about how else to get here, not a second name: a
  // reader who says "Search or ask Margince" must reach it, and none of them should
  // be made to spell out ⌘K. `name` is an exact match on the computed name, so
  // a kbd that leaked into it fails this.
  it("is named for what it does, with the shortcut kept out of that name", () => {
    const { container } = renderTopBar({ screen: "home" });
    expect(
      screen.getByRole("button", {
        name: englishCopy["shell.searchEverything"],
      }),
    ).toBeTruthy();
    // One cap per key, and the GROUP is what is hidden — a per-cap attribute
    // would leave the group announcing itself as the caps' container.
    const keys = container.querySelector(".topbar-keys");
    expect(keys?.getAttribute("aria-hidden")).toBe("true");
    // Two caps, whichever platform the test host claims to be: the chord reads
    // "⌘ then K" on a Mac and "Ctrl then K" elsewhere, and the split is what
    // keeps those one source rather than two spellings.
    // `kbd.kbd`: the caps in this strip ARE the design system's one key cap
    // (`Kbd`), not a box the top bar draws for itself, so the selector fails if
    // the strip goes back to spelling its own.
    const caps = [...(keys?.querySelectorAll("kbd.kbd") ?? [])].map(
      (cap) => cap.textContent,
    );
    expect(caps).toHaveLength(2);
    expect(caps[1]).toBe("K");
    expect(caps[0]).toMatch(/^(⌘|Ctrl)$/);
  });

  // The name is the printed words alone, so a speech-input reader's "click
  // Search or ask Margince" matches it; a screen reader hears the chord apart.
  it("takes its name from its printed words and announces the chord apart", () => {
    renderTopBar({ screen: "home" });
    const search = screen.getByRole("button", {
      name: englishCopy["shell.searchEverything"],
    });
    expect(search.hasAttribute("aria-label")).toBe(false);
    // Both modifiers answer, so both are announced: the keymap's own value.
    expect(search.getAttribute("aria-keyshortcuts")).toBe("Meta+K Control+K");
  });
});

// The page heading in the card names the page, so the bar carries no trail.
describe("Top bar's lead", () => {
  it("leads home from the company's mark at phone width", () => {
    stubPhoneViewport();
    const client = newClient();
    client.setQueryData(["me"], repSeeing(TWO_MARKS));
    renderWith(
      client,
      <TopBar route={{ screen: "deals" }} onOpenSearch={ignoreSearch} />,
    );
    // The name starts with what the chip prints (WCAG 2.5.3): the initials until
    // the square mark paints, then nothing.
    const home = screen.getByRole("link", {
      name: "D Demo GmbH home, powered by Margince",
    });
    expect(home.getAttribute("href")).toBe("/#/home");
    const mark = home.querySelector(".ws-chip-company img");
    expect(mark?.getAttribute("src")).toBe(TWO_MARKS.logo_icon_url);
    if (mark) fireEvent.load(mark);
    expect(
      screen.getByRole("link", { name: "Demo GmbH home, powered by Margince" }),
    ).toBe(home);
  });

  it("draws no trail and no mark on a wide screen", () => {
    const { container } = renderTopBar({ screen: "deals" });
    expect(screen.queryByRole("navigation")).toBeNull();
    expect(container.querySelector(".topbar-lead")).toBeNull();
    expect(container.querySelector(".topbar .ws-chip")).toBeNull();
  });

  it("leads a record with its back control alone", () => {
    const { container } = renderTopBar({ screen: "contacts", id: "p-anna" });
    const lead = container.querySelector<HTMLElement>(".topbar-lead");
    expect(lead).not.toBeNull();
    const inLead = within(lead ?? container);
    expect(inLead.getAllByRole("button")).toHaveLength(1);
    expect(inLead.getByRole("button", { name: "Back" })).toBeTruthy();
    expect(screen.queryByRole("navigation")).toBeNull();
  });
});

describe("Top bar's record steps", () => {
  const dispatcher = createShortcutDispatcher({ singleKeysOn: () => true });
  const press = (key: string) =>
    act(() =>
      dispatcher.onKeyDown(
        new KeyboardEvent("keydown", {
          key,
          code: `Key${key.toUpperCase()}`,
          cancelable: true,
        }),
      ),
    );
  const openFromList = (ids: readonly string[], id: string) => {
    rememberListAddress("#/contacts");
    rememberListOrder(
      "#/contacts",
      ids.map((one) => `#/contacts/${one}`),
    );
    window.location.hash = `#/contacts/${id}`;
  };

  afterEach(forgetListAddresses);

  it("replaces a record opened from a list with its neighbour there", () => {
    openFromList(["p-1", "p-2", "p-3"], "p-2");
    renderTopBar({ screen: "contacts", id: "p-2" });
    const before = window.history.length;

    press("j");

    expect(window.location.hash).toBe("#/contacts/p-3");
    expect(window.history.length).toBe(before);
  });

  it("leaves J to a list on the page past the end, or on a record opened from no list", () => {
    const rows = vi.fn();
    renderHook(() => useShortcutHandler("list.down", rows));

    openFromList(["p-1", "p-2"], "p-2");
    const view = renderTopBar({ screen: "contacts", id: "p-2" });
    press("j");
    expect(window.location.hash).toBe("#/contacts/p-2");
    view.unmount();

    window.location.hash = "#/contacts/p-9";
    renderTopBar({ screen: "contacts", id: "p-9" });
    press("j");

    expect(window.location.hash).toBe("#/contacts/p-9");
    expect(rows).toHaveBeenCalledTimes(2);
  });
});

describe("Top bar's Worklist entry", () => {
  const worklist = () =>
    screen.queryByRole("button", { name: englishCopy["nav.worklist"] });

  it("opens the drawer on Focus over Home as it stands, and once", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/home?daily=week";
    renderTopBar({ screen: "home" });
    const before = window.history.length;
    const entry = worklist();
    if (!entry) throw new Error("the Worklist entry is missing");

    await user.click(entry);
    await waitFor(() =>
      expect(window.location.hash).toBe(
        "#/home?daily=week&queue=1&queue_view=focus",
      ),
    );
    await user.click(entry);

    await waitFor(() => expect(window.history.length).toBe(before + 1));
    expect(window.location.hash).toBe(
      "#/home?daily=week&queue=1&queue_view=focus",
    );
  });

  it("opens it through the Worklist route elsewhere, leaving the page's dials behind", async () => {
    const user = userEvent.setup();
    window.location.hash = "#/deals?view=board";
    renderTopBar({ screen: "deals" });

    const entry = worklist();
    if (!entry) throw new Error("the Worklist entry is missing");
    await user.click(entry);

    expect(window.location.hash).toBe("#/worklist?queue_view=focus");
  });

  it("is absent while setup holds the reader, at phone width, and with Home off", () => {
    const held = render(
      <TopBar route={{ screen: "deals" }} onOpenSearch={ignoreSearch} held />,
    );
    expect(worklist()).toBeNull();
    held.unmount();

    const client = newClient();
    client.setQueryData(["me"], {
      ...repSeeing(),
      settings_availability: { disabled_features: ["home"] },
    });
    const off = renderWith(
      client,
      <TopBar route={{ screen: "deals" }} onOpenSearch={ignoreSearch} />,
    );
    expect(worklist()).toBeNull();
    off.unmount();

    stubPhoneViewport();
    renderTopBar({ screen: "deals" });
    expect(worklist()).toBeNull();
  });
});

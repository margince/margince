// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, renderHook, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { goToBindingFor } from "../lib/keymap";
import { routeHash } from "../lib/router";
import {
  setSingleKeyShortcutsOn,
  useShortcutDispatcher,
} from "../lib/shortcuts";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { newClient, render, renderWith } from "../testing/shellharness";
import { NAV } from "./nav";
import { WorkspaceRail } from "./shell";

afterEach(() => {
  cleanup();
  act(() => setSingleKeyShortcutsOn(true));
  window.location.hash = "";
});

describe("the destinations' go-to keys", () => {
  // The rail and the dialog name a destination with one word.
  it("bind every destination, in the rail's own words", () => {
    for (const item of NAV) {
      const bound = goToBindingFor(item.screen);
      expect(bound?.labelKey, item.screen).toBe(item.labelKey);
    }
  });

  // ARIA separates alternatives with a space, so "g c" would claim C alone goes there.
  it("put no aria-keyshortcuts on a row, which has no spelling for a sequence", () => {
    render(<WorkspaceRail route={{ screen: "home" }} />);
    expect(screen.getByRole("link", { name: "Contacts" })).not.toHaveAttribute(
      "aria-keyshortcuts",
    );
  });

  it.each([
    ["Leads", "G then L"],
    ["Contacts", "G then C"],
  ])(
    "show on an expanded %s row's tip, which the label already names",
    async (label, keys) => {
      render(<WorkspaceRail route={{ screen: "home" }} />);
      act(() => screen.getByRole("link", { name: label }).focus());
      expect((await screen.findByRole("tooltip")).textContent).toBe(keys);
    },
  );

  it("dismisses a keyboard tip after a pointer click", async () => {
    render(<WorkspaceRail route={{ screen: "home" }} />);
    const link = screen.getByRole("link", { name: "Contacts" });
    act(() => link.focus());
    await screen.findByRole("tooltip");
    await userEvent.setup().click(link);
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
  it("add the label before the keys on a collapsed row's tip", async () => {
    render(<WorkspaceRail route={{ screen: "home" }} collapsed />);
    act(() => screen.getByRole("link", { name: "Contacts" }).focus());
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `${en["nav.contacts"]} · G then C`,
    );
  });

  it("take the reader there on G, then the letter", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    render(<WorkspaceRail route={{ screen: "home" }} />);

    await user.keyboard("gp");
    expect(window.location.hash).toBe(routeHash({ screen: "projects" }));
  });

  // G is both the lead and the letter for Sales goals.
  it("take the reader to Sales goals on G twice", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    render(<WorkspaceRail route={{ screen: "home" }} />);

    await user.keyboard("gg");
    expect(window.location.hash).toBe(routeHash({ screen: "goals" }));
  });

  it("leave a collapsed tip with the label alone while single keys are off", async () => {
    act(() => setSingleKeyShortcutsOn(false));
    render(<WorkspaceRail route={{ screen: "home" }} collapsed />);
    const deals = screen.getByRole("link", { name: "Deals" });
    act(() => deals.focus());
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      en["nav.deals"],
    );
  });

  it("raise no tip on an expanded row while single keys are off", () => {
    act(() => setSingleKeyShortcutsOn(false));
    render(<WorkspaceRail route={{ screen: "home" }} />);
    act(() => screen.getByRole("link", { name: "Deals" }).focus());
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});

describe("the go-to keys on a tip", () => {
  const caps = (tip: HTMLElement) =>
    Array.from(tip.querySelectorAll("kbd"), (cap) => cap.textContent);

  it("take one key cap per key with the word between them", async () => {
    render(<WorkspaceRail route={{ screen: "home" }} />);
    act(() => screen.getByRole("link", { name: "Contacts" }).focus());
    const tip = await screen.findByRole("tooltip");
    expect(caps(tip)).toEqual(["G", "C"]);
    expect(tip.textContent).toBe(`G ${en["shell.shortcuts.then"]} C`);
  });

  it("keep both caps of a sequence that repeats a key, with no duplicate-key warning", async () => {
    const warn = vi.spyOn(console, "error").mockImplementation(() => {});
    render(<WorkspaceRail route={{ screen: "home" }} />);
    act(() => screen.getByRole("link", { name: en["nav.salesGoals"] }).focus());
    expect(caps(await screen.findByRole("tooltip"))).toEqual(["G", "G"]);
    expect(warn).not.toHaveBeenCalled();
    warn.mockRestore();
  });

  it("leave only the name on a collapsed row once single-key shortcuts are off", async () => {
    act(() => setSingleKeyShortcutsOn(false));
    render(<WorkspaceRail route={{ screen: "home" }} collapsed />);
    act(() => screen.getByRole("link", { name: "Contacts" }).focus());
    const tip = await screen.findByRole("tooltip");
    expect(tip.textContent).toBe(en["nav.contacts"]);
    expect(caps(tip)).toEqual([]);
  });
});

describe("a destination the installation turned off", () => {
  it("takes nobody there on G, then its letter, and its row is gone", async () => {
    const user = userEvent.setup();
    const client = newClient();
    client.setQueryData(
      ["me"],
      meFixture({
        allow: READS_RECORDS,
        settingsAvailability: { disabled_features: ["contacts"] },
      }),
    );
    window.location.hash = "#/home";
    renderHook(() => useShortcutDispatcher());
    renderWith(client, <WorkspaceRail route={{ screen: "home" }} />);
    expect(screen.queryByRole("link", { name: "Contacts" })).toBeNull();

    await user.keyboard("gc");
    expect(window.location.hash).toBe("#/home");
    await user.keyboard("gd");
    expect(window.location.hash).toBe(routeHash({ screen: "deals" }));
  });
});

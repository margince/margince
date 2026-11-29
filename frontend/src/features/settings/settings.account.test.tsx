/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AccountMenu } from "../../app/account";
import { pickOption } from "../../design-system/select-testing";
import { LOCALES, localeNameKey, translate } from "../../i18n";
import { en } from "../../i18n/en";
import { settingsHref } from "../../lib/settingsrouting";
import {
  pressProfileSave,
  profileSave,
  render,
  settingsBackend,
} from "../../testing/settings.testkit";
import { SettingsScreen } from "./settings";

// The Account tab's appearance and language: the two choices that change how
// every other screen reads. Identity and sign-in on the same tab are in
// settings.test.tsx.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  vi.stubGlobal("fetch", settingsBackend());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

describe("the Account tab's appearance and language", () => {
  // Appearance is chosen from Settings and from the account menu. The menu
  // keeps it because a reader changes it most often, from wherever they are.
  // This is where a reader who looks for it in Settings finds it.
  it("offers the appearance choice on the Account tab", async () => {
    render(<SettingsScreen route={settingsHref("account")} />);
    await waitFor(() => expect(screen.getByText("ada@acme.test")).toBeTruthy());

    expect(screen.getByRole("combobox", { name: "Language" })).toBeTruthy();
    expect(
      screen.getByRole("heading", { name: en["account.browserCard"] }),
    ).toBeTruthy();
    // A segmented choice, so every option is on screen without opening it.
    expect(
      within(screen.getByRole("group", { name: "Appearance" }))
        .getAllByRole("button")
        .map((option) => option.textContent),
    ).toEqual(["Light", "Dark", "System"]);
  });

  // One state with two faces, so both are on screen. Reading localStorage alone
  // would pass for a row that writes the key and notifies nobody. So the real
  // account menu is mounted beside the screen, and the check is that it follows.
  it("shares the clicked theme with the account menu, with no Save", async () => {
    const user = userEvent.setup();
    render(
      <>
        <SettingsScreen route={settingsHref("account")} />
        <AccountMenu />
      </>,
    );
    await waitFor(() => expect(screen.getByText("ada@acme.test")).toBeTruthy());

    await user.click(
      within(screen.getByRole("group", { name: "Appearance" })).getByRole(
        "button",
        { name: "Dark" },
      ),
    );
    expect(profileSave()).toBeNull();

    // The menu's own radio, read through the menu rather than through the store
    // underneath it. `setThemeChoice` publishes to `useSyncExternalStore`
    // subscribers, and this is one of them.
    await user.click(screen.getByRole("button", { name: /account$/i }));
    await user.click(await screen.findByRole("menuitem", { name: "Theme" }));
    expect(screen.getByRole("radio", { name: "Dark" })).toBeChecked();
  });

  it("switches the language from the Account tab once the page is saved", async () => {
    const user = userEvent.setup();
    render(<SettingsScreen route={settingsHref("account")} />);
    await waitFor(() => expect(screen.getByText("ada@acme.test")).toBeTruthy());

    await pickOption(
      user,
      screen.getByRole("combobox", { name: "Language" }),
      "Deutsch",
    );
    // A pick is a draft: the page stays in its language until Save.
    expect(screen.getByRole("heading", { name: "Sign-in" })).toBeTruthy();
    await user.click(pressProfileSave());
    // The choice reaches the chrome around the control, not only the control's
    // own face.
    expect(
      await screen.findByRole("combobox", { name: "Sprache" }),
    ).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Anmeldung" })).toBeTruthy();
  });

  // WCAG 2.2 AA 3.1.2. In this picker each option is in its own language, not
  // the page's, so a screen reader has to be told which. The list comes from
  // LOCALES: a hardcoded pair would keep passing after a fourth language came.
  it("declares each language name's own language, on the options and on the face", async () => {
    const user = userEvent.setup();
    render(<SettingsScreen route={settingsHref("account")} />);
    await waitFor(() => expect(screen.getByText("ada@acme.test")).toBeTruthy());
    const trigger = screen.getByRole("combobox", { name: "Language" });

    expect(trigger.querySelector(".select-face")?.getAttribute("lang")).toBe(
      "en",
    );
    await user.click(trigger);

    for (const locale of LOCALES) {
      const name = translate("en", localeNameKey(locale));
      const option = screen.getByRole("option", { name });
      expect(
        option.querySelector(".select-option-label")?.getAttribute("lang"),
      ).toBe(locale);
    }
  });
});

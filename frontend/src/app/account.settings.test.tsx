/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SettingsScreen } from "../features/settings/settings";
import { settingsHref } from "../lib/settingsrouting";
import {
  profileSave,
  render,
  settingsBackend,
} from "../testing/settings.testkit";
import { AccountMenu } from "./account";

// The account menu and Settings → Account offer one appearance choice. Here
// in the shell's folder because only the shell may import both sides.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  vi.stubGlobal("fetch", settingsBackend());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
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

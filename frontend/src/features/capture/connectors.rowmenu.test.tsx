/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { MessagingRowMenu } from "./connectors.rowmenu";

afterEach(cleanup);

it("lists every item in one order: checks, then settings, then retry, with Disconnect apart", async () => {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <MessagingRowMenu
        label="Actions for Shop"
        pending={false}
        check={{ label: "connectors.whatsapp.checkSetup", open: vi.fn() }}
        onSetup={vi.fn()}
        onCredentials={vi.fn()}
        onReaders={vi.fn()}
        onPlan={vi.fn()}
        capture={<button type="button">Pause</button>}
        onRetry={vi.fn()}
        onDisconnect={vi.fn()}
      />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Actions for Shop" }));
  const items = screen
    .getAllByRole("button")
    .filter((item) => item.getAttribute("aria-label") !== "Actions for Shop")
    .map((item) => item.textContent);
  expect(items).toEqual([
    en["connectors.whatsapp.checkSetup"],
    en["connectors.business.setup"],
    en["connectors.business.replaceCredentials"],
    en["connectors.tgbiz.changeReaders"],
    en["chatplan.menu"],
    "Pause",
    en["connectors.business.retryEvents"],
    en["connectors.disconnect"],
  ]);
});

it("names a bot's credentials as its token", async () => {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <MessagingRowMenu
        label="Actions for Bot"
        pending={false}
        onCredentials={vi.fn()}
        credentialsLabel="connectors.telegramEditToken"
      />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Actions for Bot" }));
  expect(
    within(document.body).getByRole("button", {
      name: en["connectors.telegramEditToken"],
    }),
  ).toBeVisible();
});

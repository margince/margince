/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import type { Route } from "../../lib/router";
import { CopyRecordLink } from "./copyrecordlink";

const ID = "01a00000-0000-7000-8000-000000000004";

afterEach(cleanup);

async function copied(route: Route): Promise<readonly string[]> {
  const user = userEvent.setup();
  const clipboard = stubClipboard("accepts");
  render(
    <LocaleProvider>
      <ToastProvider>
        <CopyRecordLink route={route} />
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: en["record.copyLink"] }));
  await waitFor(() => expect(clipboard.written).toHaveLength(1));
  expect(await screen.findByText(en["record.linkCopied"])).toBeTruthy();
  return clipboard.written;
}

// The bar names the record by its fragment alone, so the button is where the
// link a chat preview can read comes from.
it.each(["contacts", "companies", "deals"] as const)(
  "copies the card path a preview reads for a %s record",
  async (screenName) => {
    expect(await copied({ screen: screenName, id: ID })).toEqual([
      `${location.origin}/r/${screenName}/${ID}#/${screenName}/${ID}`,
    ]);
  },
);

// No preview card answers for these kinds, so the link is the app's own address.
it.each(["leads", "projects"] as const)(
  "copies the app's own address for a %s record",
  async (screenName) => {
    expect(await copied({ screen: screenName, id: ID })).toEqual([
      `${location.origin}/#/${screenName}/${ID}`,
    ]);
  },
);

it("says what to do instead when the browser refuses the copy", async () => {
  const user = userEvent.setup();
  stubClipboard("refuses");
  render(
    <LocaleProvider>
      <ToastProvider>
        <CopyRecordLink route={{ screen: "deals", id: ID }} />
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: en["record.copyLink"] }));
  expect(await screen.findByText(en["record.copyLinkFailed"])).toBeTruthy();
});

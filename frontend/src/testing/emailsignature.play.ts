// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, userEvent, waitFor, within } from "storybook/test";
import { type Locale, translate } from "../i18n";

/** Opens the signature editor, whose button is disabled until the signature loads. */
export async function openSignatureEditor(
  canvasElement: HTMLElement,
  locale: Locale = "en",
): Promise<void> {
  const edit = await within(canvasElement).findByRole("button", {
    name: translate(locale, "settings.signatureEdit"),
  });
  await waitFor(() => expect(edit).toBeEnabled());
  await userEvent.click(edit);
  await within(canvasElement.ownerDocument.body).findByRole("dialog");
}

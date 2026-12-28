/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { mountQueue, WAITING } from "../../testing/scheduledsends.testkit";
import type { ScheduledSend } from "./scheduledqueue";
import { Recipient } from "./scheduledsends.recipient";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const LENA = "lena.fischer@brandt.example";
const contact = (address: string, company?: string) => ({
  address,
  contact: { id: "c1", name: "Lena Fischer", company_name: company },
});

const MESSAGE: ScheduledSend = {
  id: WAITING.id,
  status: "scheduled",
  scheduled_at: WAITING.scheduled_at,
  scheduled_tz: WAITING.scheduled_tz,
  subject: WAITING.subject,
  to: WAITING.to,
  version: 1,
  created_at: WAITING.created_at,
  updated_at: WAITING.updated_at,
};

const draw = (over: Partial<ScheduledSend>) =>
  render(
    <LocaleProvider initial="en">
      <p data-testid="line">
        <Recipient send={{ ...MESSAGE, ...over }} />
      </p>
    </LocaleProvider>,
  );
const visible = () =>
  screen.getByTestId("line").querySelector("span")?.textContent;

it("names the contact and company, and describes the line with the address", () => {
  draw({ to: [LENA], recipient_contacts: [contact(LENA, "Brandt GmbH")] });
  const line = screen.getByText("Lena Fischer, Brandt GmbH");
  expect(line).toHaveAccessibleDescription(
    `Lena Fischer, Brandt GmbH (${LENA})`,
  );
  expect(line).not.toHaveAttribute("tabindex");
});

it("names a contact with no company alone, and counts the other recipients", () => {
  draw({
    to: [LENA, "ops@brandt.example", "cfo@brandt.example"],
    recipient_contacts: [contact(LENA)],
  });
  expect(visible()).toBe("Lena Fischer and 2 more");
});

it.each<[string, Partial<ScheduledSend>]>([
  ["no contact", { to: [LENA] }],
  [
    "a contact of another recipient only",
    {
      to: [LENA],
      recipient_contacts: [contact("ops@brandt.example", "Brandt GmbH")],
    },
  ],
])("shows the address when the first recipient has %s", (_, over) => {
  draw(over);
  expect(visible()).toBe(LENA);
  expect(screen.getByText(LENA)).not.toHaveAttribute("aria-describedby");
});

it("names the contact and the address in the delete dialog", async () => {
  const user = userEvent.setup();
  mountQueue([
    {
      ...WAITING,
      to: [LENA],
      recipient_contacts: [contact(LENA, "Brandt GmbH")],
    },
  ]);
  await user.click(
    await screen.findByRole("button", {
      name: `Actions for ${WAITING.subject}`,
    }),
  );
  await user.click(await screen.findByRole("button", { name: /^Delete: / }));
  expect((await screen.findByRole("dialog")).textContent).toContain(
    `To Lena Fischer, Brandt GmbH (${LENA}) · `,
  );
});

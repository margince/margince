// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { type Translator, translate } from "../i18n";
import { dealRow } from "../testing/home.fixtures";
import { actionText, dueText, type RowWords } from "./homedealrow";

const t: Translator = (key, params) => translate("en", key, params);
const words: RowWords = {
  t,
  locale: "en",
  zone: browserZone(),
  companyZone: browserZone(),
  now: Date.parse("2030-01-15T10:00:00Z"),
};

const mailTo = (object: string, window_passed = false) =>
  dealRow("d1", "act_now", {
    action: { kind: "email", label: { verb: "Write", object } },
    due: {
      at: "2030-01-15T09:00:00Z",
      has_time: true,
      owner: "buyer",
      window_passed,
    },
    source: {
      kind: "request",
      party: { id: "c1", name: object },
    },
  });

it("names a contact by the first word after a title", () => {
  expect(actionText(mailTo("Dr. Anne Weiss"), t)).toBe("Write to Anne");
  expect(actionText(mailTo("Dr. Anne Weiss", true), t)).toBe(
    "Offer Anne a new time",
  );
  expect(dueText(mailTo("Dr. Anne Weiss"), words)).toMatch(/^Anne asked: /);
});

it("names nobody when the contact's name is a title alone or beside an address", () => {
  expect(actionText(mailTo("Dr."), t)).toBe("Write");
  expect(actionText(mailTo("Dr. a@b.co"), t)).toBe("Write");
  expect(actionText(mailTo("Dr.", true), t)).toBe("Offer a new time");
  expect(dueText(mailTo("Dr."), words)).toMatch(/^The buyer asked: /);
});

it("keeps the first word of a first and last name with no title", () => {
  expect(actionText(mailTo("Daniel Roth"), t)).toBe("Write to Daniel");
});

it("writes to a surname with no first name by the whole surname", () => {
  expect(actionText(mailTo("Dr. van Dijk"), t)).toBe("Write to van Dijk");
});

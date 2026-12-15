// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { dealRow } from "../testing/home.fixtures";
import { dealSentence } from "./homedealrow";

const quoted = dealRow("d1", "waiting", {
  source: {
    kind: "exchange",
    activity_kind: "email",
    email_excerpt: "Nächste Woche",
  },
});

it.each([
  ["de", "„Nächste Woche“"],
  ["en", "“Nächste Woche”"],
  ["vi", "“Nächste Woche”"],
] as const)(
  "quotes the buyer's words as %s writes quotations",
  (locale, want) => {
    const t = (key: MessageKey, params?: Record<string, string>) =>
      translate(locale, key, params);
    expect(dealSentence(quoted, t)).toBe(want);
  },
);

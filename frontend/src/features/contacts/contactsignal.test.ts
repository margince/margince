// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import { contactSignal } from "./contactsignal";

const ZONE = FIXTURE_TIMEZONE;
// Noon on 11 Dec 2026 in the record's zone, whatever the machine's clock.
const NOW = Date.parse("2026-12-11T11:00:00Z");

describe("a contact row's signal", () => {
  it("turns quiet on the day the contact page calls the contact quiet", () => {
    expect(
      contactSignal({ last_activity_at: "2026-11-27T11:00:00Z" }, NOW, ZONE),
    ).toEqual({ kind: "touched", age: { unit: "day", count: 14 } });
    expect(
      contactSignal({ last_activity_at: "2026-11-26T11:00:00Z" }, NOW, ZONE),
    ).toEqual({ kind: "quiet", days: 15 });
  });

  it("is nothing for a contact nobody has touched", () => {
    expect(contactSignal({ last_activity_at: null }, NOW, ZONE)).toBeNull();
  });
});

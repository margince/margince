// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { useNow } from "../../format/now";

type Identity = components["schemas"]["ChatIdentity"];
type Started = components["schemas"]["ChatVerificationStarted"];

/** Where one network stands: `code` is shown in this tab, `waiting` was asked
 *  for before a reload or in another tab. */
export type Step = "none" | "code" | "waiting" | "expired" | "confirmed";

/** What this tab remembers of a network's code. The code is never put in the
 *  query cache, because the server shows it once. */
type Kept = Readonly<{
  started: Started | null;
  /** The end time the list last gave for a waiting code. */
  listed: string | undefined;
  /** `canceled` holds until the list drops the row, a moment after the cancel. */
  ended: "expired" | "canceled" | null;
}>;

const NOTHING_KEPT: Kept = { started: null, listed: undefined, ended: null };
const EXPIRED: Kept = { ...NOTHING_KEPT, ended: "expired" };

// A row that leaves the list this long before its end time did not expire.
const EXPIRY_MARGIN_MS = 60_000;

export const isConfirmed = (row: Identity | undefined) =>
  row?.account_hint !== undefined;

// An unreadable time compares false, so it counts as passed.
const passed = (instant: string, now: number) => !(now < Date.parse(instant));

/** What to keep after the list says `row` at `now`. A late code is filed as a
 *  customer message, so one past its end time is dropped. */
function nextKept(kept: Kept, row: Identity | undefined, now: number): Kept {
  if (isConfirmed(row)) return NOTHING_KEPT;
  const until = row?.expires_at;
  if (kept.ended === "canceled") {
    return until === undefined ? NOTHING_KEPT : kept;
  }
  if (kept.ended === "expired") {
    return until && !passed(until, now) ? NOTHING_KEPT : kept;
  }
  const end = kept.started?.expires_at ?? until ?? kept.listed;
  const takenBack = kept.listed !== undefined && until === undefined;
  const judgedAt = takenBack ? now + EXPIRY_MARGIN_MS : now;
  if (end !== undefined && passed(end, judgedAt)) return EXPIRED;
  if (takenBack) return NOTHING_KEPT;
  return kept.listed === until ? kept : { ...kept, listed: until };
}

function stepOf(kept: Kept, row: Identity | undefined, now: number): Step {
  if (isConfirmed(row)) return "confirmed";
  if (kept.ended !== null) return kept.ended === "expired" ? "expired" : "none";
  const until = row?.expires_at;
  if (until === undefined || passed(until, now)) return "none";
  // Another tab's newer code replaces this one, and has an end time of its own.
  const own = kept.started?.expires_at;
  return own !== undefined && Date.parse(own) === Date.parse(until)
    ? "code"
    : "waiting";
}

/** The step a network is at, and the code this tab asked for while it works. */
export function useChatCode(row: Identity | undefined) {
  const [kept, setKept] = useState(NOTHING_KEPT);
  const ticks = row?.expires_at !== undefined || kept.started !== null;
  const now = useNow(ticks ? 1000 : 0);
  const current = nextKept(kept, row, now);
  if (current !== kept) setKept(current);
  const step = stepOf(current, row, now);
  return {
    step,
    code: step === "code" ? (current.started?.code ?? null) : null,
    keep: (started: Started) => setKept({ ...NOTHING_KEPT, started }),
    drop: () => setKept({ ...NOTHING_KEPT, ended: "canceled" }),
  };
}

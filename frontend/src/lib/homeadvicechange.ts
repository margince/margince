// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The line the open drawer shows when new buyer evidence changed the advice
// of the deal it is showing. The seller's draft is not touched by it.

import { useState } from "react";
import { formatTimeOfDay } from "../format/format";
import type { Locale, Translator } from "../i18n";
import type { HomeDealRow } from "./homedeals";

// What the row cites and says. A change of both is news; a reworded sentence
// on the same evidence is not.
type Advice = Readonly<{ evidence: string; sentence: string }>;

function adviceOf(row: HomeDealRow): Advice {
  const { source } = row;
  return {
    evidence: `${source.ref?.id ?? ""}|${source.at ?? ""}`,
    sentence: row.sentence.text,
  };
}

/** True when the row now rests on other evidence and says something else. */
export function adviceChanged(before: HomeDealRow, after: HomeDealRow) {
  const was = adviceOf(before);
  const now = adviceOf(after);
  return (
    now.evidence !== was.evidence &&
    now.sentence !== was.sentence &&
    Boolean(after.source.at)
  );
}

const MAIL = new Set(["email", "message"]);

/** The one line above the new advice, or undefined when the row names no time. */
export function adviceChangeLine(
  row: HomeDealRow,
  t: Translator,
  locale: Locale,
  zone: string,
): string | undefined {
  const at = row.source.booked_at ?? row.source.at;
  if (!at) return undefined;
  const reply = MAIL.has(row.source.activity_kind ?? "");
  const key = reply
    ? "home.drawer.adviceUpdated.replied"
    : "home.drawer.adviceUpdated.news";
  return t(key, {
    name: row.source.party?.name ?? t("home.drawer.adviceUpdated.buyer"),
    time: formatTimeOfDay(at, locale, zone),
  });
}

/**
 * The deal row to show and the change line for it. The line appears when a
 * later read of the same deal changes its advice, and goes when the drawer
 * moves to another deal. Nothing here touches the seller's draft.
 */
export function useAdviceChange(row: HomeDealRow) {
  const [seen, setSeen] = useState(row);
  const [changed, setChanged] = useState(false);
  if (seen !== row) {
    if (seen.id !== row.id) setChanged(false);
    else if (adviceChanged(seen, row)) setChanged(true);
    setSeen(row);
  }
  return changed;
}

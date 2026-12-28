// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { writtenAsMarkdown } from "../design-system/activitytimeline";
import type { FocusEvidence } from "../design-system/focuscard";
import { markdownLines } from "../design-system/markdown-text";
import { ACTIVITY_KIND_LABEL } from "../design-system/timelineentry";
import { isTranscriptActivity } from "../design-system/transcriptread";
import { activityDay, activityHasHappened } from "../format/activitywhen";
import { formatDayMonth } from "../format/format.dates";
import type { Locale, Translator } from "../i18n";
import { labelFor } from "./labelfor";
import { messageDetail, NOT_HELD, readerOpens } from "./standingmarks";
import { displayedBody, displayedSubject } from "./systemdisplay";
import type { WrittenByWriter } from "./writtenby";

type Activity = components["schemas"]["Activity"];

/** The newest thing said on a record, in the words of the row that said it. */
export type StandingLatest = Readonly<{
  id: string;
  // Margince filed it, so the line names Margince.
  byMargince: boolean;
  // Who wrote its words, where the row says so.
  writtenBy?: WrittenByWriter;
  kind: string;
  // Who it was from or to, when the row names them.
  detail?: string;
  when: string;
  // Its words; absent, the evidence is its byline alone.
  text?: string;
  // Opens the record's History, where the whole row is.
  onOpen?: () => void;
}>;

// Mail a machine sent on its own says nothing about where the record stands.
// Margince's own notes do: they carry the reason for a change it made.
const SAYS_NOTHING = new Set(["calendar", "sending_system", "bulk"]);

/**
 * The newest thing said on the record, read off the timeline its page holds.
 * That is a note, the notes of a call or meeting held, or a message's text.
 * A task is a promise, not a state, and withheld or noise rows say nothing a
 * reader may see. Nor does a note of a Margince change since overruled or undone. Undefined when nothing on the page says anything.
 */
export function latestWord(
  rows: readonly Activity[] | undefined,
  words: Readonly<{
    t: Translator;
    locale: Locale;
    zone: string;
    // The zone a date-only row is read in.
    record: string;
    // The instant the page was read at; nothing after it has been said.
    asOf: string;
    onOpen?: () => void;
  }>,
): StandingLatest | undefined {
  const asOf = Date.parse(words.asOf);
  let newest: { row: Activity; text: string } | undefined;
  for (const row of rows ?? []) {
    const text = saidIn(row);
    if (
      text &&
      activityHasHappened(row, asOf, words.record) &&
      (!newest ||
        Date.parse(row.occurred_at) > Date.parse(newest.row.occurred_at))
    ) {
      newest = { row, text };
    }
  }
  if (!newest) {
    return undefined;
  }
  return latestOf(newest.row, newest.text, words);
}

type LatestWords = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  onOpen?: () => void;
}>;

function latestOf(
  row: Activity,
  text: string | undefined,
  { t, locale, zone, onOpen }: LatestWords,
): StandingLatest {
  return {
    id: row.id,
    byMargince: row.automatic_kind === "product",
    writtenBy: bodyWriter(row),
    kind: t(labelFor(ACTIVITY_KIND_LABEL, row.kind)),
    detail: messageDetail(row, t) ?? colleagueName(row),
    when: activityDay(
      row.occurred_at,
      row.occurred_precision,
      locale,
      zone,
      formatDayMonth,
    ),
    text,
    onOpen,
  };
}

// The server lists the parts a model wrote. A row with no system display says
// nothing about its writer.
function bodyWriter({
  system_display: display,
}: Activity): WrittenByWriter | undefined {
  if (!display) {
    return undefined;
  }
  return display.generated_parts?.includes("body") ? "model" : "deterministic";
}

/**
 * One row the card names as its evidence, in the shape of the newest word. Who,
 * what and when make the byline; its own words, else its subject, the quote.
 * A row this reader may not open is no evidence to them.
 */
export function rowEvidence(
  row: Activity,
  words: LatestWords,
): FocusEvidence | undefined {
  if (!readerOpens(row) || row.change_overruled) {
    return undefined;
  }
  const text = saidIn(row) ?? (displayedSubject(row)?.trim() || undefined);
  return evidenceOf(latestOf(row, text, words));
}

/** The newest word as a Focus card's evidence: what said it and when, then
 *  its words. */
export function latestEvidence(
  latest: StandingLatest | undefined,
): FocusEvidence | undefined {
  return latest ? evidenceOf(latest) : undefined;
}

function evidenceOf(latest: StandingLatest): FocusEvidence {
  return {
    head: [latest.kind, latest.detail, latest.when].filter(Boolean).join(" · "),
    quote: latest.text,
    byMargince: latest.byMargince,
    writtenBy: latest.writtenBy,
    activityId: latest.id,
    onOpen: latest.onOpen,
  };
}

/**
 * The rows a record's evidence may quote. A message from them the server did
 * not count as theirs (no sender on file) is left out. So the quote never
 * dates a reply later than the served `last_inbound_at` beside it.
 */
export function heardRows(
  rows: readonly Activity[] | undefined,
  lastInboundAt: string | null | undefined,
): Activity[] {
  const heard = lastInboundAt
    ? Date.parse(lastInboundAt)
    : Number.NEGATIVE_INFINITY;
  return (rows ?? []).filter(
    (row) =>
      (row.email_summary?.direction ?? row.direction) !== "inbound" ||
      Date.parse(row.occurred_at) <= heard,
  );
}

/**
 * The newest thing said on a contact or company, as its Focus card's
 * evidence. A message no sender is on file for is left out (`heardRows`).
 */
export function saidEvidence(
  rows: readonly Activity[] | undefined,
  record: Readonly<{ as_of: string; last_inbound_at?: string | null }>,
  words: Readonly<{ t: Translator; locale: Locale; zone: string }>,
  onOpen?: () => void,
): FocusEvidence | undefined {
  return latestEvidence(
    latestWord(heardRows(rows, record.last_inbound_at), {
      ...words,
      record: words.zone,
      asOf: record.as_of,
      onOpen,
    }),
  );
}

// The words a row says about the record, or undefined when it says none.
function saidIn(row: Activity): string | undefined {
  if (
    row.kind === "task" ||
    row.archived_at ||
    row.change_overruled ||
    !readerOpens(row) ||
    ["other", "noise"].includes(row.capture_label ?? "") ||
    SAYS_NOTHING.has(row.automatic_kind ?? "")
  ) {
    return undefined;
  }
  if (NOT_HELD.has(row.meeting_status ?? "")) {
    return undefined;
  }
  if (row.kind === "email" || row.kind === "message") {
    return (
      (row.email_summary?.preview ?? displayedBody(row))?.trim() || undefined
    );
  }
  const own = displayedBody(row) ?? displayedSubject(row);
  // What a rep writes is markdown, so the preview is the text History renders.
  const written =
    own &&
    writtenAsMarkdown({ kind: row.kind, transcript: isTranscriptActivity(row) })
      ? markdownLines(own).join("\n")
      : own;
  return written?.trim() || undefined;
}

// A note names the colleague who wrote it; a machine's note names nobody.
function colleagueName(row: Activity): string | undefined {
  const by = row.created_by;
  return by?.actor_type === "human"
    ? by.actor_name?.trim() || undefined
    : undefined;
}

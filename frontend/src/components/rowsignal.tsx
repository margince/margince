// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../design-system/atoms";
import { DealSignalBadge } from "../design-system/dealcard";
import { CellStrip } from "../design-system/listtable";
import { type AgeParts, formatAgeParts } from "../format/format";
import { listDayNear } from "../format/listformat";
import { formatAgeAgo, formatAgeAhead } from "../format/relativetime";
import { type Locale, useLocale, useT } from "../i18n";
import type { RowSignal } from "../lib/rowsignal";

/**
 * A row's live signal: its state first, then how long, in whole words
 * ("Quiet 250 days"). What asks the reader to act is a warning `Badge`; a
 * neutral fact is secondary text.
 */
export function RowSignalView({
  signal,
  now,
  zone,
}: Readonly<{ signal: RowSignal; now: number; zone: string }>) {
  const t = useT();
  const { locale } = useLocale();
  switch (signal.kind) {
    case "stalled":
      return <DealSignalBadge signal={signal} />;
    case "quiet":
      return (
        <Badge job="status" tone="warning">
          {t("list.signal.quiet", {
            age: formatAgeParts({ unit: "day", count: signal.days }, locale),
          })}
        </Badge>
      );
    case "touched":
      return (
        <span className="lt-signal-fact">
          {touchedWords(signal.age, t, locale)}
        </span>
      );
    case "neverTouched":
      return (
        <Badge job="status" tone="warning">
          {t("list.signal.neverTouched")}
        </Badge>
      );
    case "replyDue": {
      const words = t("list.signal.replyDue", {
        when: formatAgeAhead(signal.within, locale),
      });
      return signal.soon ? (
        <Badge job="status" tone="warning">
          {words}
        </Badge>
      ) : (
        <span className="lt-signal-fact">{words}</span>
      );
    }
    case "replyOverdue":
      return (
        <Badge job="status" tone="danger">
          {t("list.signal.replyOverdue", {
            age: formatAgeParts(signal.by, locale),
          })}
        </Badge>
      );
    case "nextStep":
      return <NextStep signal={signal} now={now} zone={zone} />;
  }
}

/** A touch under an hour is "just now"; one on today's or the day before's date is named by its day. */
function touchedWords(
  age: AgeParts,
  t: ReturnType<typeof useT>,
  locale: Locale,
): string {
  if (age.unit === "day" && age.count <= 1) {
    return t(
      age.count === 0
        ? "list.signal.touchedToday"
        : "list.signal.touchedYesterday",
    );
  }
  if (age.count === 0) {
    return t("list.signal.touchedJustNow");
  }
  return t("list.signal.touched", { when: formatAgeAgo(age, locale) });
}

function NextStep({
  signal,
  now,
  zone,
}: Readonly<{
  signal: Extract<RowSignal, { kind: "nextStep" }>;
  now: number;
  zone: string;
}>) {
  const { locale } = useLocale();
  if (signal.overdueDays > 0) {
    return (
      <CellStrip>
        <DealSignalBadge
          signal={{ kind: "overdue", days: signal.overdueDays }}
        />
        {signal.subject && (
          <span className="lt-signal-subject">{signal.subject}</span>
        )}
      </CellStrip>
    );
  }
  const day = signal.due
    ? listDayNear(signal.due, locale, zone, new Date(now))
    : null;
  return (
    <span title={signal.subject ?? undefined}>
      {day && <span className="t-num">{day}</span>}
      {day && signal.subject && " · "}
      {signal.subject}
    </span>
  );
}

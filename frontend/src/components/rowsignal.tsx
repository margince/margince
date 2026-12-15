// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../design-system/atoms";
import { DealSignalBadge } from "../design-system/dealcard";
import { CellStrip } from "../design-system/listtable";
import { type AgeParts, formatAgeParts } from "../format/format";
import { listDayNear } from "../format/listformat";
import { type Locale, useLocale, useT } from "../i18n";
import type { RowSignal } from "../lib/rowsignal";

/**
 * A row's live signal. What asks the reader to act is a warning `Badge` in
 * words; a neutral fact is secondary text.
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
    case "untouched":
      return (
        <span className="lt-signal-fact">{t("deals.lastSignalNone")}</span>
      );
    case "replyDue": {
      const words = t("list.signal.replyDue", {
        age: formatAgeParts(signal.within, locale),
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

/** A touch with no whole unit behind it is "just now", or "today" for a dated one. */
function touchedWords(
  age: AgeParts,
  t: ReturnType<typeof useT>,
  locale: Locale,
): string {
  if (age.count > 0) {
    return t("list.signal.touched", { age: formatAgeParts(age, locale) });
  }
  return age.unit === "day"
    ? t("list.signal.touchedToday")
    : t("list.signal.touchedJustNow");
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

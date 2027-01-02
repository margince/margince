// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealRelevanceAnswers } from "../../../components/dealdecline";
import { OverviewRow } from "../../../design-system/overviewcard";
import type { Translator } from "../../../i18n";
import type { MessageKey } from "../../../i18n/en";
import type { DealMarginceReview } from "../../../lib/marginchanges";

type Closing = NonNullable<DealMarginceReview["closing"]>;
type Day = (at: string) => string;
type HeldDay = (activity: NonNullable<Closing["meeting"]>) => string;

/** The sentences that name a date when the server sends one. */
const DATED: Partial<Record<Closing["why"], MessageKey>> = {
  customer_waiting: "changes.closing.dated.customer_waiting",
  answered_earlier: "changes.closing.dated.answered_earlier",
  silence_too_short: "changes.closing.dated.silence_too_short",
};

function closingLine(
  closing: Closing,
  t: Translator,
  day: Day,
  heldDay: HeldDay,
): string {
  const { why, next_on, meeting } = closing;
  if (meeting) {
    return t("changes.closing.meeting", {
      date: heldDay(meeting),
      subject: meeting.subject || t("changes.review.noSubject"),
    });
  }
  const dated = DATED[why];
  if (next_on && dated) {
    return t(dated, { date: day(next_on) });
  }
  return t(`changes.closing.why.${why}`);
}

/**
 * The latest check, when it left no verdict or the card has no other row that
 * dates it.
 */
function CheckStatus({
  review,
  checked,
  t,
  day,
}: Readonly<{
  review: DealMarginceReview;
  // Whether the card already shows the last finished check.
  checked: boolean;
  t: Translator;
  day: Day;
}>) {
  const { missed, checked_at } = review;
  if (missed) {
    return (
      <OverviewRow
        title={t(`changes.review.missed.${missed.result}`, {
          date: day(missed.at),
        })}
        sub={
          checked_at
            ? t("changes.review.lastGood", { date: day(checked_at) })
            : t("changes.review.noneYet")
        }
      />
    );
  }
  if (checked) {
    return null;
  }
  return (
    <OverviewRow
      title={
        checked_at
          ? t("changes.review.checked", { date: day(checked_at) })
          : t("changes.review.notYet")
      }
    />
  );
}

/**
 * Where an open deal's review stands. It shows the latest attempt, why the deal
 * stays open, and the messages that still need an answer.
 */
export function DealReviewRows({
  dealId,
  review,
  checked,
  t,
  day,
  heldDay,
}: Readonly<{
  dealId: string;
  review: DealMarginceReview;
  checked: boolean;
  t: Translator;
  day: Day;
  heldDay: HeldDay;
}>) {
  const { closing, messages } = review;
  return (
    <>
      <CheckStatus review={review} checked={checked} t={t} day={day} />
      {closing && (
        <OverviewRow
          title={t(
            closing.why === "would_close"
              ? "changes.closing.dueTitle"
              : "changes.closing.title",
          )}
          sub={closingLine(closing, t, day, heldDay)}
          right={
            closing.meeting?.answerable ? (
              <DealRelevanceAnswers
                activityId={closing.meeting.id}
                dealId={dealId}
                answers={["unrelated"]}
              />
            ) : undefined
          }
        />
      )}
      {messages.map(({ activity, why, shared }) => (
        <OverviewRow
          key={activity.id}
          title={t("changes.review.question", {
            subject: activity.subject || t("changes.review.noSubject"),
          })}
          sub={[
            heldDay(activity),
            t(`changes.review.unplaced.${why}`),
            shared ? t("changes.review.shared") : "",
          ]
            .filter(Boolean)
            .join(" · ")}
          right={
            activity.answerable ? (
              <DealRelevanceAnswers
                activityId={activity.id}
                dealId={dealId}
                answers={["relevant", "unrelated"]}
              />
            ) : undefined
          }
        />
      ))}
    </>
  );
}

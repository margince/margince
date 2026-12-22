// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Sparkles } from "lucide-react";
import { useEffect, useRef } from "react";
import type { components } from "../api/schema";
import { formatDateTime, formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { Badge } from "./atoms";
import { ChipFace, chipClass } from "./chipface";
import "./commitmentreview.css";
import "./readings.css";
import { Disclosure } from "./disclosure";
import { Heading } from "./heading";
import { usePrefersReducedMotion } from "./motion";
import { Panel, PanelBody, PanelRow } from "./panel";

type Admission = components["schemas"]["CommitmentAdmission"];
const REASONS: Readonly<Record<string, MessageKey>> = {
  calendar_notice: "commitment.review.calendarNotice",
  historical_without_current_deadline: "commitment.review.historical",
  before_mailbox_history_baseline: "commitment.review.beforeBaseline",
  later_context_not_assessed: "commitment.review.incomplete",
  later_context_not_read: "commitment.review.incomplete",
  source_text_incomplete: "commitment.review.sourceIncomplete",
  source_text_unassessed: "commitment.review.sourceUnassessed",
  source_time_unknown: "commitment.review.unknownDate",
  source_time_contradicted: "commitment.review.conflictingDates",
  meeting_cancelled: "commitment.review.canceledMeeting",
  meeting_not_yet_held: "commitment.review.pendingMeeting",
  source_unavailable: "commitment.review.unavailable",
  semantic_completed: "commitment.review.completed",
  semantic_conditional: "commitment.review.conditional",
  semantic_optional: "commitment.review.optional",
  semantic_request: "commitment.review.request",
  semantic_unclear: "commitment.review.unclear",
  semantic_unassessed: "commitment.review.unclear",
  promiser_not_assignable: "commitment.review.noPromiser",
};

export function CommitmentReview({
  decisions,
  zone,
  focused = false,
}: Readonly<{
  decisions?: readonly Admission[];
  zone: string;
  /** The reader came for these: the section opens and scrolls into view. */
  focused?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const withheld =
    decisions?.filter((decision) => !decision.current_work) ?? [];
  const title = useScrolledTo(focused && withheld.length > 0);
  if (withheld.length === 0) return null;
  return (
    <Disclosure
      className="commitment-review"
      summary={<span ref={title}>{t("commitment.review.title")}</span>}
      open={focused || undefined}
    >
      <Panel>
        <PanelBody>
          <p>{t("commitment.review.detail")}</p>
        </PanelBody>
        {withheld.map((decision) => (
          <PanelRow key={decision.locator}>
            <Heading as="h4" size="small">
              {decision.summary}
            </Heading>
            <p>
              {t(REASONS[decision.outcome] ?? "commitment.review.unavailable")}
            </p>
            {decision.source_quote && (
              <blockquote>{decision.source_quote}</blockquote>
            )}
            {decision.meaning?.condition && (
              <p>
                {t("commitment.review.conditionWords", {
                  words: decision.meaning.condition,
                })}
              </p>
            )}
            {decision.meaning?.deadline_quote && (
              <p>
                {t("commitment.review.deadlineWords", {
                  words: decision.meaning.deadline_quote,
                })}
              </p>
            )}
            <p className="t-caption">
              {t("commitment.review.evaluated", {
                when: formatDateTime(decision.evaluated_at, locale, zone),
              })}
            </p>
          </PanelRow>
        ))}
      </Panel>
    </Disclosure>
  );
}

// Brings the section's title into view once it is drawn and asked for. Once
// per ask: the reader may scroll away from it and read the message above.
function useScrolledTo(wanted: boolean) {
  const title = useRef<HTMLSpanElement>(null);
  const reduced = usePrefersReducedMotion();
  useEffect(() => {
    if (wanted) {
      title.current?.scrollIntoView?.({
        block: "start",
        behavior: reduced ? "auto" : "smooth",
      });
    }
  }, [wanted, reduced]);
  return title;
}

// CommitmentReviewFlag counts the commitments an agent read in a message and
// held back. With `onOpen` it is a chip that opens them in the message's drawer.
export function CommitmentReviewFlag({
  count = 0,
  onOpen,
}: Readonly<{ count?: number; onOpen?: () => void }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (count <= 0) return null;
  const label = plural("commitment.review.count", count, {
    count: formatNumber(count, locale),
  });
  return onOpen ? (
    <button
      type="button"
      className={`${chipClass({ "chip-dense": true })} commitment-review-chip`}
      aria-haspopup="dialog"
      onClick={onOpen}
    >
      <ChipFace mark={<Sparkles size={12} aria-hidden="true" />}>
        {label}
      </ChipFace>
    </button>
  ) : (
    <Badge tone="ai" job="status">
      {label}
    </Badge>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment } from "react";
import { EntityRef } from "../../components/entityref";
import { Badge } from "../../design-system/atoms";
import { SheetStory } from "../../design-system/sheetstory";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import type { WeeklyReview } from "./brief.queries";

import "./brief.weekly.css";

// What the week taught, as a chapter of the report, which names it. A week
// that taught nothing, or that nobody read, has no chapter.
//
// EVERY LEARNING SHOWS WHAT IT RESTS ON. The narrative above this describes a
// week the reader can already see; a learning is a claim about cause that they
// cannot check against anything on the page. The citations are what make it
// checkable, so they are drawn beside the claim rather than folded away — a
// lesson whose sources are one click out of sight is a lesson read as fact.

type Learnings = NonNullable<WeeklyReview["learnings"]>;
type Learning = Learnings["items"][number];

// The four shapes, and the label each carries. A closed map rather than a
// formatted key: a kind the server adds without a label here would otherwise
// reach a reader as a raw enum value.
const KIND_LABEL: Readonly<Record<Learning["kind"], MessageKey>> = {
  worked: "brief.weekly.learnings.worked",
  did_not_work: "brief.weekly.learnings.didNotWork",
  pattern: "brief.weekly.learnings.pattern",
  experiment: "brief.weekly.learnings.experiment",
};

export function LearningsPanel({
  learnings,
}: Readonly<{ learnings: Learnings | undefined }>) {
  const t = useT();
  // A week with no learning draws no chapter: an empty one would read as a
  // lesson the week did not teach.
  if (!learnings?.items.length) return null;
  // Each lesson is a brief of its section, so the sheet's rule parts them.
  return (
    <>
      {learnings.items.map((item) => (
        <LearningItem
          // Keyed on what the learning RESTS ON, not its position. Every
          // learning has a first citation: one citing nothing is refused.
          key={`${item.citations[0]?.subject_id}-${item.kind}`}
          learning={item}
        />
      ))}
      <p className="t-caption brief-weekly-learnings-caveat">
        <Badge tone="ai">{t("co.assistant.aiTag")}</Badge>{" "}
        {t("brief.weekly.learnings.caveat")}
      </p>
    </>
  );
}

function LearningItem({ learning }: Readonly<{ learning: Learning }>) {
  const t = useT();
  return (
    <SheetStory
      size="brief"
      kicker={t(labelFor(KIND_LABEL, learning.kind))}
      headline={learning.text}
      byline={learning.citations.map((c, at) => (
        <Fragment key={`${c.subject_type}-${c.subject_id}`}>
          {at > 0 && " · "}
          {/* A deal links through to its record; a commitment is a row of the
            rep's own plan with no 360 to send them to, so it is named and
            not linked.

            Either way the label is the one FROZEN into the week, passed so
            the link does not resolve today's name — a deal renamed in March
            must not relabel the lesson it taught in January. */}
          {c.subject_type === "deal" ? (
            <EntityRef kind="deal" id={c.subject_id} name={c.label} />
          ) : (
            c.label
          )}
        </Fragment>
      ))}
    />
  );
}

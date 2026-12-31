// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import {
  type BriefSentence,
  type OpenReceipt,
  SentenceList,
} from "../../components/citations";
import { Eyebrow } from "../../design-system/eyebrow";
import { PanelBody } from "../../design-system/panel";
import { Meter } from "../../design-system/readings";
import { VoiceBlock } from "../../design-system/voiceblock";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import "../../components/company360.css";

type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type SubScoreDimension = NonNullable<
  GrowthFit["sub_scores"]
>[number]["dimension"];

export type FitOpens = Readonly<{
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  // Opens a cited message in the page's email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
}>;

const SUB_SCORE_LABELS: Record<SubScoreDimension, MessageKey> = {
  industry_fit: "co.growthFit.dim.industryFit",
  company_size: "co.growthFit.dim.companySize",
  transformation_need: "co.growthFit.dim.transformationNeed",
  access: "co.growthFit.dim.access",
};

/** The band taken apart: each dimension with its score and the reason for it. */
export function GrowthFitScores({ fit }: Readonly<{ fit: GrowthFit }>) {
  const t = useT();
  const { locale } = useLocale();
  if (!fit.sub_scores?.length) {
    return null;
  }
  return (
    <PanelBody>
      <ul className="co-growth-fit-scores">
        {fit.sub_scores.map((sub) => {
          const label = t(labelFor(SUB_SCORE_LABELS, sub.dimension));
          return (
            <li key={sub.dimension} className="co-growth-fit-score">
              <span className="co-growth-fit-score-head">
                <span>{label}</span>
                <span className="co-growth-fit-score-value">
                  {formatNumber(sub.score, locale)}
                </span>
              </span>
              <Meter value={sub.score} max={100} flat dense label={label} />
              <span className="co-growth-fit-score-reason t-caption">
                {sub.reason}
              </span>
            </li>
          );
        })}
      </ul>
    </PanelBody>
  );
}

/**
 * The claims behind a band. A group with nothing in it is left out: an empty
 * "Limiting factors" would read as a finding that there are none.
 */
export function GrowthFitReasons({
  fit,
  ...opens
}: Readonly<{ fit: GrowthFit }> & FitOpens) {
  const t = useT();
  const sides = [
    { key: "co.growthFit.positive", sentences: fit.positive_factors },
    { key: "co.growthFit.negative", sentences: fit.negative_factors },
  ] as const;
  const rows = [
    { key: "co.growthFit.whitespace", sentences: fit.whitespace },
    { key: "co.growthFit.objections", sentences: fit.objections },
    {
      key: "co.growthFit.angle",
      sentences: fit.recommended_angle ? [fit.recommended_angle] : undefined,
    },
  ] as const;
  const argued = sides.filter((side) => side.sentences?.length);
  return (
    <>
      {argued.length > 0 && (
        <PanelBody className={argued.length > 1 ? "co-worth-split" : undefined}>
          {argued.map((side) => (
            <VoiceBlock
              key={side.key}
              label={<Eyebrow as="h4">{t(side.key)}</Eyebrow>}
            >
              <Sentences sentences={side.sentences} {...opens} />
            </VoiceBlock>
          ))}
        </PanelBody>
      )}
      {rows.map(
        (row) =>
          Boolean(row.sentences?.length) && (
            <ReasonRow key={row.key} label={row.key}>
              <Sentences sentences={row.sentences} {...opens} />
            </ReasonRow>
          ),
      )}
    </>
  );
}

// The head's AI mark and each label say who wrote these and what they are, so
// no line opens with a chip or a word for its kind.
function Sentences({
  sentences,
  ...opens
}: Readonly<{ sentences: readonly BriefSentence[] | undefined }> & FitOpens) {
  return (
    <SentenceList
      kind="insight"
      quiet
      natures={false}
      sentences={[...(sentences ?? [])]}
      {...opens}
    />
  );
}

function ReasonRow({
  label,
  children,
}: Readonly<{ label: MessageKey; children: ReactNode }>) {
  const t = useT();
  return (
    <PanelBody className="co-worth-row">
      <Eyebrow as="h4" className="co-worth-row-label">
        {t(label)}
      </Eyebrow>
      <div>{children}</div>
    </PanelBody>
  );
}

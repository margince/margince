// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { OpenReceipt } from "../../components/citations";
import { Callout } from "../../design-system/callout";
import { ChapterJump, Chapters } from "../../design-system/chapter";
import {
  Building2,
  Gauge,
  ListChecks,
  Network,
  ScrollText,
} from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { valueFor } from "../../lib/labelfor";
import type { Company, Company360View } from "./companies";
import { ConnectionsChapter } from "./companyconnections";
import { useCompanyFacts } from "./companyfacts.query";
import { FactsChapter } from "./companyfactspanel";
import {
  BAND_LABELS,
  GrowthFitChapter,
  useGrowthFit,
} from "./companygrowthfit";
import { useOpenEdits } from "./companyopenedits";
import { ProfileChapter } from "./companyprofilechapter";
import { useNarrative } from "./companyprofiletab";
import { useCompanyEditGate } from "./companyrail";
import { RecordChapter } from "./companyrecordchapter";
import { isTechnicalFact } from "./companytechnical";
import { hasWorkInFlight } from "./companywork";
import "./companyprofilechapter.css";

export { profileFieldLabel } from "../../format/companyprofilelabels";

type TabProps = Readonly<{
  company: Company;
  view?: Company360View;
  onOpenHistory?: () => void;
  // The page's own read-only sentence, by id, for an archived company's edges.
  refusedReasonId?: string;
  nameOf?: (entityType: string, entityId: string) => string | undefined;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail?: (activityId: string) => void;
}>;

/**
 * The company's reference material as five chapters. Each chapter runs its own
 * read, so a failed composite read never hides the profile or the facts.
 */
export function CompanyProfileTab({
  active,
  ...props
}: TabProps & Readonly<{ active: boolean }>): ReactNode {
  return active ? <ProfileTabBody {...props} /> : null;
}

function ProfileTabBody({
  company,
  view,
  onOpenHistory,
  refusedReasonId,
  nameOf,
  onOpenRecord,
  onOpenReceipt,
  onOpenEmail,
}: TabProps) {
  const { canEdit, reason } = useCompanyEditGate(company);
  const live = !company.archived_at;
  const judged = live && view !== undefined && !hasWorkInFlight(view);
  const [editingFit, onEditingFit] = useOpenEdits();
  const opens = { onOpenRecord, onOpenReceipt, onOpenEmail };
  return (
    <Chapters>
      <div className="co-profile-top">
        {reason && <Callout tone="info" kind="standing" title={reason} />}
        {judged ? (
          <JumpWithFit company={company} />
        ) : (
          <ProfileJump company={company} />
        )}
      </div>
      <ProfileChapter company={company} nameOf={nameOf} {...opens} />
      <FactsChapter
        company={company}
        canEdit={canEdit}
        onOpenHistory={onOpenHistory}
      />
      {(judged || editingFit) && (
        <GrowthFitChapter
          company={company}
          onEditing={onEditingFit}
          {...opens}
        />
      )}
      <ConnectionsChapter
        company={company}
        canEdit={canEdit}
        refusedReasonId={live ? undefined : refusedReasonId}
      />
      <RecordChapter company={company} />
    </Chapters>
  );
}

function JumpWithFit({ company }: Readonly<{ company: Company }>) {
  const t = useT();
  const partOf = usePartOf();
  const fit = useGrowthFit(company.id).data;
  // An abstention shows the count of inputs, as does a band this build lacks.
  const band =
    fit && fit.band !== "unknown"
      ? valueFor(BAND_LABELS, fit.band, undefined)
      : undefined;
  const inputs = fit?.data_completeness;
  return (
    <ProfileJump
      company={company}
      fit={{
        reading: band
          ? t(band)
          : inputs && partOf(inputs.present, inputs.expected),
      }}
    />
  );
}

function ProfileJump({
  company,
  fit,
}: Readonly<{ company: Company; fit?: Readonly<{ reading?: string }> }>) {
  const t = useT();
  const { locale } = useLocale();
  const partOf = usePartOf();
  const narrative = useNarrative(company);
  const facts = useCompanyFacts(company.id).data?.filter(
    (fact) => !isTechnicalFact(fact),
  );
  return (
    <ChapterJump
      label={t("contact.chapter.jump")}
      chapters={[
        {
          id: "co-profile",
          title: t("co.chapter.profile"),
          icon: <Building2 />,
          reading: narrative.loaded
            ? partOf(
                narrative.filled.length,
                narrative.filled.length + narrative.missing.length,
              )
            : undefined,
        },
        {
          id: "co-facts",
          title: t("co.chapter.facts"),
          icon: <ListChecks />,
          reading: facts && formatNumber(facts.length, locale),
        },
        ...(fit
          ? [
              {
                id: "co-fit",
                title: t("co.growthFit.title"),
                icon: <Gauge />,
                reading: fit.reading,
              },
            ]
          : []),
        {
          id: "co-connections",
          title: t("co.chapter.connections"),
          icon: <Network />,
        },
        {
          id: "co-record",
          title: t("contact.chapter.recordKeeping"),
          icon: <ScrollText />,
        },
      ]}
    />
  );
}

function usePartOf() {
  const t = useT();
  const { locale } = useLocale();
  return (done: number, total: number) =>
    t("co.chapter.partOf", {
      done: formatNumber(done, locale),
      total: formatNumber(total, locale),
    });
}

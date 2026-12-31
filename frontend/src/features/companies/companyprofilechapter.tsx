// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { OpenReceipt } from "../../components/citations";
import { EmptyState, PendingBody, Skeleton } from "../../design-system/atoms";
import { Chapter } from "../../design-system/chapter";
import { Building2 } from "../../design-system/icons";
import { PanelBody } from "../../design-system/panel";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { SiteReadVerb, useLatestSiteRead } from "./companydeepread";
import { DossierSummary, DossierVerb, useDossier } from "./companydossier";
import { useCompanyFacts } from "./companyfacts.query";
import {
  NarrativeColumns,
  NarrativeMissing,
  useNarrativeEditor,
} from "./companynarrative";
import { KeyFigures } from "./companyprofilefigures";
import { emptyMeansNotOnSite, useNarrative } from "./companyprofiletab";
import { useCompanyEditGate } from "./companyrail";
import { companyWebsite } from "./companywebsite";
import "./companyprofilechapter.css";

type Company = components["schemas"]["Company"];

/** What the company sells, who buys it and why. */
export function ProfileChapter({
  company,
  ...opens
}: Readonly<{
  company: Company;
  nameOf?: (entityType: string, entityId: string) => string | undefined;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail?: (activityId: string) => void;
}>) {
  const t = useT();
  const { canEdit } = useCompanyEditGate(company);
  const narrative = useNarrative(company);
  const facts = useCompanyFacts(company.id);
  const latestRead = useLatestSiteRead(company.id);
  const dossier = useDossier(company.id);
  const editor = useNarrativeEditor(company, canEdit && narrative.loaded);
  const known = narrative.filled.length > 0 || (facts.data?.length ?? 0) > 0;
  const readThrough = emptyMeansNotOnSite(latestRead.data?.status);
  const loading =
    narrative.query.isPending || facts.isPending || latestRead.isPending;
  return (
    <Chapter
      id="co-profile"
      title={t("co.chapter.profile")}
      answer={t("co.chapter.profileAnswer")}
      action={
        known && !company.archived_at ? (
          <DossierVerb dossier={dossier} />
        ) : undefined
      }
    >
      {loading ? (
        <ProfileSkeleton />
      ) : narrative.query.isError ? (
        <PanelBody>
          <QueryStates
            query={narrative.query}
            pendingLabel={t("co.chapter.profile")}
          >
            {null}
          </QueryStates>
        </PanelBody>
      ) : (
        <>
          <DossierSummary dossier={dossier} {...opens} />
          <KeyFigures company={company} facts={facts.data ?? []} />
          {narrative.filled.length === 0 && (
            <PanelBody>
              <EmptyState
                glyph={Building2}
                action={
                  canEdit &&
                  companyWebsite(company) && (
                    <SiteReadVerb companyId={company.id} />
                  )
                }
              >
                {t("co.profile.empty")}
              </EmptyState>
            </PanelBody>
          )}
          <NarrativeColumns
            companyId={company.id}
            fields={narrative.filled}
            canEdit={canEdit}
            onEdit={editor.edit}
          />
          <NarrativeMissing
            fields={narrative.missing}
            lead={readThrough ? "co.profile.notOnSite" : "co.profile.notFilled"}
            canEdit={canEdit}
            onEdit={editor.edit}
          />
        </>
      )}
      {/* Outside the states above: a refetch that fails must not close it. */}
      {editor.element}
    </Chapter>
  );
}

const SKELETON_FIGURES = ["a", "b", "c", "d"] as const;
const SKELETON_FIELDS = ["a", "b", "c"] as const;

// The shape of a filled chapter, so the page under it does not move.
function ProfileSkeleton() {
  const t = useT();
  return (
    <>
      <div className="co-figures-strip">
        <PendingBody label={t("state.loading")} lines={0} />
        <div className="co-figures">
          {SKELETON_FIGURES.map((key) => (
            <div key={key} className="co-figure-pending">
              <Skeleton width={96} height={32} />
            </div>
          ))}
        </div>
      </div>
      <div className="co-narrative">
        {(["sells", "buys"] as const).map((side) => (
          <div key={side} className="co-narrative-side">
            <Skeleton width={160} height={32} />
            {SKELETON_FIELDS.map((key) => (
              <div key={key} className="co-narrative-pending">
                <Skeleton width={96} />
                <Skeleton width="100%" />
                <Skeleton width="80%" />
              </div>
            ))}
          </div>
        ))}
      </div>
    </>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { AppLink } from "../../../design-system/applink";
import { Badge } from "../../../design-system/atoms";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../../../design-system/overviewcard";
import { useLocale, useT } from "../../../i18n";
import type { MessageKey } from "../../../i18n/en";
import { useCanWrite } from "../../../lib/capability";
import { labelFor } from "../../../lib/labelfor";
import { translatedLabel } from "../../../lib/labeltranslation";
import { unwrap } from "../../../lib/problem";
import { BLOCKED_REASON_LABEL } from "../../../lib/stagemoves";

type Check = components["schemas"]["DealStageCheck"];
type Criterion = components["schemas"]["DealStageCriterion"];

// What would settle a criterion still missing, by the kind of proof it takes.
const NEXT_ACTION: Record<Criterion["kind"], MessageKey> = {
  buyer_confirmed: "deal.stageCheck.next.buyerConfirmed",
  terms_accepted: "deal.stageCheck.next.termsAccepted",
  event_held: "deal.stageCheck.next.eventHeld",
  document_signed: "deal.stageCheck.next.documentSigned",
  role_identified: "deal.stageCheck.next.roleIdentified",
  custom: "deal.stageCheck.next.custom",
  legal_reviewed: "deal.stageCheck.next.legalReviewed",
};

/**
 * What the deal's stage asks for, which of it the evidence shows, and what is
 * not set up. Missing setup is the admin's to fix; missing proof the seller's.
 */
export function DealStageCheckCard({
  dealId,
  stageId,
}: Readonly<{ dealId: string; stageId: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const canSetUp = useCanWrite("pipeline", "update");
  const read = useQuery({
    // The stage is part of the key: a move changes what is asked.
    queryKey: ["deal-stage-check", dealId, stageId],
    queryFn: async () =>
      unwrap(
        await api.GET("/deals/{id}/stage-evidence", {
          params: { path: { id: dealId } },
        }),
      ).stage_check ?? null,
  });
  const check = read.data;
  if (!check || (!check.automatic_move && check.criteria.length === 0)) {
    return null;
  }
  const reason = check.automatic_move?.blocked_reason;
  const needsSetup = reason === "no_criteria" || reason === "optional_only";
  return (
    <OverviewCard
      title={t("deal.stageCheck.title", {
        name: translatedLabel(
          check.stage_name,
          check.stage_name_translations,
          locale,
        ),
      })}
      action={
        needsSetup && canSetUp ? (
          <AppLink href="#/settings/deals">
            {t("deal.stageCheck.setUp")}
          </AppLink>
        ) : undefined
      }
      foot={<StandingLine check={check} canSetUp={canSetUp} />}
    >
      {check.criteria.length > 0 && (
        <OverviewList>
          {check.criteria.map((criterion) => (
            <OverviewRow
              key={criterion.criterion_id}
              title={criterion.label}
              sub={
                criterion.met
                  ? undefined
                  : t(labelFor(NEXT_ACTION, criterion.kind))
              }
              right={<CriterionBadge criterion={criterion} />}
            />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

function CriterionBadge({ criterion }: Readonly<{ criterion: Criterion }>) {
  const t = useT();
  if (criterion.met) {
    return (
      <Badge job="status" tone="success">
        {t("deal.stageCheck.met")}
      </Badge>
    );
  }
  return criterion.required ? (
    <Badge job="status" tone="warning">
      {t("deal.stageCheck.missing")}
    </Badge>
  ) : (
    <Badge job="category">{t("deal.stageCheck.optional")}</Badge>
  );
}

// One line on whether Margince moves this deal, and who acts if it cannot.
function StandingLine({
  check,
  canSetUp,
}: Readonly<{ check: Check; canSetUp: boolean }>) {
  const t = useT();
  const move = check.automatic_move;
  if (!move) return null;
  if (move.blocked_reason) {
    const setup = move.blocked_reason !== "manual_only";
    return (
      <>
        {t(labelFor(BLOCKED_REASON_LABEL, move.blocked_reason))}{" "}
        {t(
          !setup || canSetUp
            ? "deal.stageCheck.moveYourself"
            : "deal.stageCheck.askAdmin",
        )}
      </>
    );
  }
  return t(move.enabled ? "deal.stageCheck.ready" : "deal.stageCheck.off");
}

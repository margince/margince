// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Mail, Phone } from "lucide-react";
import { useState } from "react";
import { api } from "../../api/client";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { LeadDealReview } from "../../components/leaddealreview";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useClaimRecord } from "../../lib/claimrecord";
import { homeDealsKey } from "../../lib/homedeals";
import { labelFor } from "../../lib/labelfor";
import { isLeadNotice } from "../../lib/leadassessment";
import { leadKey } from "../../lib/leadkeys";
import { ACTION_PARAM, CALL_ACTION } from "../../lib/leads.address";
import { problemCodeOf, unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useWriteTo } from "../../lib/writeto";
import type { HomeLeadRow } from "./homeleadrow";

/** Opens the composer filed under the lead, or the lead when nothing hosts one. */
function useReply(id: string): () => void {
  const writeTo = useWriteTo();
  return () => {
    if (writeTo) writeTo({ entityType: "lead", entityId: id });
    else navigate({ screen: "leads", id });
  };
}

const TAKE_VERBS = {
  email: "home.lead.verb.takeReply",
  call: "home.lead.verb.takeCall",
  open_lead: "home.lead.verb.take",
} as const;

const OWN_VERBS = {
  email: "home.lead.verb.reply",
  call: "home.lead.verb.call",
  open_lead: "home.lead.verb.open",
} as const;

const callLead = (id: string) =>
  navigate({ screen: "leads", id }, new Map([[ACTION_PARAM, CALL_ACTION]]));

/** Who owns the lead now, read once another seat has taken it first. */
function useOwnerName(id: string, enabled: boolean): string | undefined {
  const owner = useQuery({
    queryKey: leadKey(id),
    queryFn: async () =>
      unwrap(await api.GET("/leads/{id}", { params: { path: { id } } })),
    enabled,
  });
  const { options } = useRecordOwnerOptions(enabled);
  const ownerId = owner.data?.owner_id;
  return options.find((option) => option.value === ownerId)?.label;
}

/**
 * The lead's one main action, as its Home row draws it. An owned lead opens the
 * composer or the call. An unassigned lead is taken first, in one write that
 * fails for the second seat. The composer or the call opens once it is yours. A seat that lost the race sees who took the lead.
 */
export function LeadAction({
  row,
  className,
  onPress,
}: Readonly<{
  row: HomeLeadRow;
  className?: string;
  /** Home's row: the press opens the drawer on this lead; the drawer's own action does the work. */
  onPress?: () => void;
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const claim = useClaimRecord("lead", row.id);
  const reply = useReply(row.id);
  const [lost, setLost] = useState(false);
  const owner = useOwnerName(row.id, lost);
  const kind =
    row.action.kind === "email" && isLeadNotice(row)
      ? "open_lead"
      : row.action.kind;
  const go = () => {
    if (kind === "call") callLead(row.id);
    else if (kind === "open_lead") navigate({ screen: "leads", id: row.id });
    else reply();
  };
  const take = useMutation({
    mutationFn: () => claim(row.version),
    onSuccess: go,
    onError: (error) => {
      const code = problemCodeOf(error);
      if (code === "version_skew" || code === "permission_denied") {
        setLost(true);
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: homeDealsKey }),
  });
  if (lost) {
    return (
      <p className="home-row-held" role="status">
        {owner
          ? t("home.lead.takenBy", { name: owner })
          : t("home.lead.takenByColleague")}
      </p>
    );
  }
  const label = t(labelFor(row.unassigned ? TAKE_VERBS : OWN_VERBS, kind));
  const Icon = kind === "email" ? Mail : kind === "call" ? Phone : null;
  const press = () => {
    if (onPress) onPress();
    else if (row.unassigned) take.mutate();
    else go();
  };
  return (
    <>
      <Button
        variant="primary"
        className={className}
        disabled={take.isPending}
        aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
        onClick={press}
      >
        {Icon && <Icon aria-hidden="true" />}
        {label}
      </Button>
      {row.suggest_deal && (
        <LeadDealReview lead={row} className="link-button" />
      )}
      {take.isError && !lost && (
        <ErrorLine>{t("home.lead.takeFailed")}</ErrorLine>
      )}
    </>
  );
}

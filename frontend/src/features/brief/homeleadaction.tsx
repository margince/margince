// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Mail, Phone } from "lucide-react";
import { useState } from "react";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { Button } from "../../design-system/atoms";
import { WriteRefused } from "../../design-system/querystates";
import { type Translator, useT } from "../../i18n";
import { useClaimRecord } from "../../lib/claimrecord";
import { firstName } from "../../lib/homedealrow";
import { homeDealsKey } from "../../lib/homedeals";
import { labelFor } from "../../lib/labelfor";
import { leadQuery } from "../../lib/lead.queries";
import { ACTION_PARAM, CALL_ACTION } from "../../lib/leads.address";
import { problemCodeOf } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { openWithTool, type QueueTool } from "../../lib/worklistrouting";
import { useWriteTo } from "../../lib/writeto";
import type { HomeLeadRow } from "./homeleadrow";

/** Opens the composer filed under the lead, or the lead when nothing hosts one. */
export function useLeadReply(id: string): () => void {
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
  email: "home.action.email",
  call: "home.action.call",
  open_lead: "home.lead.verb.open",
} as const;

/** The lead's verb, as its row and its story print it. */
export function leadVerb(row: HomeLeadRow, t: Translator): string {
  return t(labelFor(row.unassigned ? TAKE_VERBS : OWN_VERBS, row.action.kind), {
    name: firstName(row.name),
  });
}

/** The drawer opens its composer on a reply the reader owns. */
export const leadTool = (row: HomeLeadRow): QueueTool | undefined =>
  row.action.kind === "email" && !row.unassigned ? "write" : undefined;

const callLead = (id: string) =>
  navigate({ screen: "leads", id }, new Map([[ACTION_PARAM, CALL_ACTION]]));

/** Who owns the lead now, read once another seat has taken it first. */
function useOwnerName(id: string, enabled: boolean): string | undefined {
  const owner = useQuery({ ...leadQuery(id), enabled });
  const { options } = useRecordOwnerOptions(enabled);
  const ownerId = owner.data?.owner_id;
  return options.find((option) => option.value === ownerId)?.label;
}

/** An unassigned lead is taken in one write that fails for the second seat,
 * and that seat sees who took it. */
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
  const reply = useLeadReply(row.id);
  const [lost, setLost] = useState(false);
  const owner = useOwnerName(row.id, lost);
  const kind = row.action.kind;
  const go = () => (kind === "call" ? callLead(row.id) : reply());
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
  const label = leadVerb(row, t);
  const Icon = kind === "email" ? Mail : kind === "call" ? Phone : null;
  const press = () => {
    if (onPress) {
      openWithTool(onPress, leadTool(row));
    } else if (row.unassigned) take.mutate();
    else if (kind === "open_lead") navigate({ screen: "leads", id: row.id });
    else go();
  };
  return (
    <>
      <Button
        variant={onPress ? "ghost" : "primary"}
        className={className}
        disabled={take.isPending}
        aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
        onClick={press}
      >
        {Icon && <Icon aria-hidden="true" />}
        {label}
      </Button>
      {take.isError && !lost && (
        <WriteRefused titleKey="home.lead.takeFailed" error={take.error} />
      )}
    </>
  );
}

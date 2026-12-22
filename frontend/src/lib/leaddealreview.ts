// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { isOpenStatus } from "../format/leadstatus";
import { grants, useCanMutate } from "./capability";
import { isLeadNotice } from "./leadassessment";
import { ACTION_PARAM, REVIEW_DEAL_ACTION } from "./leads.address";
import { routeHash } from "./router";
import { useMe } from "./session";

type Lead = components["schemas"]["Lead"];
type HomeLead = components["schemas"]["HomeLeadRow"];

function homeRow(lead: Lead | HomeLead): lead is HomeLead {
  return (
    "channels" in lead &&
    typeof lead.channels === "object" &&
    lead.channels !== null &&
    "email" in lead.channels
  );
}

export function useDealReviewHref(lead: Lead | HomeLead) {
  const me = useMe().data;
  const mutable = useCanMutate();
  if (
    !lead.suggest_deal ||
    isLeadNotice(lead) ||
    lead.lead_intent !== "buyer" ||
    !lead.assessment_reason?.trim() ||
    !mutable
  )
    return undefined;
  const eligible = homeRow(lead)
    ? !lead.unassigned && lead.channels.email
    : lead.writable &&
      isOpenStatus(lead.status) &&
      !lead.archived_at &&
      !lead.qualified_deal_id &&
      lead.owner_id === me?.user.id &&
      Boolean(lead.email?.trim());
  if (
    !eligible ||
    !grants(me, "lead", "update") ||
    !grants(me, "contact", "create") ||
    !grants(me, "deal", "create")
  )
    return undefined;
  return `${routeHash({ screen: "leads", id: lead.id })}?${new URLSearchParams({ [ACTION_PARAM]: REVIEW_DEAL_ACTION })}`;
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The lead page's head, in the registers the contact page reads in: its facts
// joined on one line under the name, then a pills row. Who holds the lead, and
// how it reached its status, are rows of its details.

import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import type { components } from "../../api/schema";
import { CompanyPeekLink } from "../../components/companypeek";
import { EntityRef } from "../../components/entityref";
import {
  LeadStatusBadge,
  LeadTestBadge,
} from "../../components/leadstatusbadge";
import { OwnerPick } from "../../components/ownerpick";
import type { SectionFlow } from "../../components/sectionedit";
import { fetchGrants } from "../../components/share.parts";
import { Badge } from "../../design-system/atoms";
import { VisibilityBadge } from "../../design-system/visibility";
import { leadStatusLabel } from "../../format/leadstatus";
import { useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import { LeadCompanyName } from "./leadcompany";
import type { LeadWriter } from "./leads";

type Lead = components["schemas"]["Lead"];

// The parts of the line under the name: what this lead does, and where. The
// company is a link once a human linked it, and the typed name before; the
// offer to link a match is the head's meta (`LeadCompanyOffer`).
export function LeadSubtitle({ lead }: Readonly<{ lead: Lead }>): ReactNode {
  const mayReadCompany = useCan("company", "read");
  return (
    <>
      {lead.title && <span>{lead.title}</span>}
      {(lead.company_id || lead.company_name?.trim()) && (
        <span>
          {lead.company_id && mayReadCompany ? (
            <CompanyPeekLink companyId={lead.company_id} />
          ) : (
            <LeadCompanyName lead={lead} />
          )}
        </span>
      )}
    </>
  );
}

// Who else may open the lead, read off its grants: "Shared" once one exists,
// "Not shared" before. A reader the grants are not shown to gets no pill,
// rather than a guess. Pressing it opens the share screen, from the access
// chip a contact's and a company's head draw.
function LeadSharePill({ lead }: Readonly<{ lead: Lead }>): ReactNode {
  const t = useT();
  const grants = useQuery({
    queryKey: ["record-grants", "lead", lead.id],
    queryFn: () => fetchGrants("lead", lead.id),
  });
  if (!grants.isSuccess) {
    return null;
  }
  const shared = (grants.data?.length ?? 0) > 0;
  const label = shared
    ? t("visibility.workspace")
    : t("record.details.notShared");
  // A lead nobody may change cannot be shared further, the same refusal the
  // menu's Share verb states. So its pill is a fact and not a door.
  if (lead.archived_at || lead.writable === false) {
    return <Badge job="category">{label}</Badge>;
  }
  return (
    <button
      type="button"
      className="lead-share-pill"
      onClick={() => navigate({ screen: "share", id: "lead", id2: lead.id })}
    >
      <VisibilityBadge
        state={shared ? "selected" : "private"}
        label={label}
        opens
      />
    </button>
  );
}

// The pills under the name: that this is a lead, where it stands on the
// ladder, and who else may open it. `stage` is the status as a chip that
// opens the ladder, where the page offers it.
export function LeadPulse({
  lead,
  stage,
}: Readonly<{ lead: Lead; stage?: ReactNode }>): ReactNode {
  const t = useT();
  // Bare pills, as the contact's marks are: the head's pill row spaces them.
  return (
    <>
      {/* A kind, not a reading: a tag with no state colour, unlike the
          pills beside it that open. */}
      <Badge job="category">{t("lead.marker")}</Badge>
      {stage ? (
        <>
          {stage}
          {lead.colleague_test_at && <LeadTestBadge />}
        </>
      ) : (
        <LeadStatusBadge
          status={lead.status}
          archived={Boolean(lead.archived_at)}
          colleagueTest={Boolean(lead.colleague_test_at)}
        />
      )}
      <LeadSharePill lead={lead} />
    </>
  );
}

/** Who holds the lead. */
export function LeadOwnerName({ lead }: Readonly<{ lead: Lead }>) {
  const t = useT();
  const meId = useMe().data?.user?.id;
  if (!lead.owner_id) {
    return t("lead.unassigned");
  }
  return lead.owner_id === meId ? (
    t("lead.ownerYou")
  ) : (
    <EntityRef kind="user" id={lead.owner_id} />
  );
}

// An unowned lead is not writable; its claim is the way out of the queue. An
// owned one moves only for a reader who may change it, and a closed one never.
function useOwnerRefused(lead: Lead): boolean {
  const mayAssign = useCanWrite("lead", "update");
  const held = Boolean(lead.owner_id) && lead.writable === false;
  return Boolean(lead.archived_at) || !mayAssign || held;
}

/** Whether this reader may take the lead: it is open, and nobody owns it. */
export function useMayClaimLead(lead: Lead): boolean {
  const refused = useOwnerRefused(lead);
  return !refused && !lead.owner_id;
}

/** The owner handover as a flow of the team section, with the claim of an unowned lead. */
export function useLeadOwnerFlow(
  lead: Lead,
  writer: LeadWriter,
): Readonly<{ flow?: SectionFlow; element: ReactNode }> {
  const t = useT();
  const meId = useMe().data?.user?.id;
  const [open, setOpen] = useState(false);
  if (useOwnerRefused(lead)) {
    return { element: null };
  }
  return {
    flow: {
      label: t("lead.ownerLabel"),
      reading: <LeadOwnerName lead={lead} />,
      open: () => setOpen(true),
    },
    element: (
      <OwnerPick
        opener="caller"
        open={open}
        onClose={() => setOpen(false)}
        record={lead}
        assign={(ownerId, opened) => writer.assign(ownerId, opened, meId)}
        unassign={writer.unassign}
        invalidate="leads"
        recordKey="lead"
        pending={writer.patch.isPending}
      />
    ),
  };
}

// What moved a system-set Engaged, in the few words the status row has.
const SET_BY_TRIGGER = {
  inbound_reply: "lead.ladder.setByReply",
  meeting_booked: "lead.ladder.setByBooking",
  meeting_held: "lead.ladder.setByMeeting",
} as const;

// How the system or a user put the lead on its rung, after the rung's name.
export function statusSetBy(lead: Lead, t: ReturnType<typeof useT>): string {
  const label = t(leadStatusLabel(lead.status));
  if (lead.status_set_by === "human") {
    return t("lead.ladder.byHand", { label });
  }
  if (lead.status_set_by !== "system") {
    return label;
  }
  const trigger = lead.qualification_evidence?.trigger;
  return trigger && lead.status === "engaged"
    ? t(labelFor(SET_BY_TRIGGER, trigger), { label })
    : t("lead.ladder.automatic", { label });
}

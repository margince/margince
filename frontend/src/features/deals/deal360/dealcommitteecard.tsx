// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../../api/schema";
import {
  useArchiveRecordAssignment,
  useRecordAssignments,
} from "../../../components/recordassignments.queries";
import { RecordTeamAssign } from "../../../components/recordteamassign";
import {
  AddRelationshipAction,
  fetchRelationships,
  type Relationship,
  roleShown,
  scopeQueryKey,
} from "../../../components/relationships";
import {
  EditRelationshipAction,
  useEdgeVerbs,
  useRelationshipRemoval,
} from "../../../components/relationshipverbs";
import { Button } from "../../../design-system/atoms";
import { ErrorLine } from "../../../design-system/errorline";
import { IconAction } from "../../../design-system/iconaction";
import { X } from "../../../design-system/icons";
import { OverviewCard } from "../../../design-system/overviewcard";
import { activityDay } from "../../../format/activitywhen";
import { useLocale, useT } from "../../../i18n";
import { useCanWrite } from "../../../lib/capability";
import { useMemberName } from "../../../lib/membernames";
import { useViewerZone } from "../../../lib/viewerzone";
import {
  type AddSeat,
  AddSeatIcon,
  CommitteeReading,
  committeeFoot,
  type SeatExtras,
} from "./dealcommittee";
import { CommitteeLines } from "./dealcommitteelinelist";
import { committeeLines } from "./dealcommitteelines";
import {
  type CommitteeColleague,
  committeeTeam,
  DEAL_SEATS_SOURCE,
} from "./dealcommitteeteam";

type DealCoverage = components["schemas"]["DealCoverage"];

/**
 * DealCommitteeCard is the deal's committee on its Overview. It names who of
 * ours works the deal and in what job, and who of the buyer sits on it and how
 * engaged. Each seat the coverage rules find missing carries the verb that
 * fills it, and each buyer seat opens its contact.
 *
 * A writer finds a seat's Edit and Remove on its row. A seat Margince added
 * carries its mark, and a colleague it added can be taken off here.
 */
export function DealCommitteeCard({
  dealId,
  companyId,
  ownerId,
  coverage,
  withheld,
  pending,
  refusedReasonId,
  canWrite,
  roleLabel,
}: Readonly<{
  dealId: string;
  companyId?: string | null;
  ownerId?: string | null;
  coverage?: DealCoverage;
  withheld: boolean;
  pending: boolean;
  // The page's one sentence about why this deal takes no changes. A seat is
  // written through the deal's own write gate, so the same fact that refuses
  // Edit refuses the verb.
  refusedReasonId?: string;
  // Whether this reader may write the deal. A seat is written through the
  // deal's write gate, so a reader it refuses is offered no seat verb.
  canWrite: boolean;
  // A stakeholder role in the reader's words.
  roleLabel: (role: string) => string;
}>) {
  const t = useT();
  const [naming, setNaming] = useState(false);
  const canCreate = useCanWrite("relationship", "create") && canWrite;
  const canChange = canWrite;
  const { locale } = useLocale();
  const zone = useViewerZone();
  const assignments = useRecordAssignments("deal", dealId);
  const ownerName =
    useMemberName(ownerId).data ??
    assignments.data?.find((held) => held.subject_id === ownerId)?.subject_name;
  const team = committeeTeam({
    owner: ownerId && ownerName ? { id: ownerId, name: ownerName } : undefined,
    assignments: assignments.data ?? [],
    coverage,
    t,
    locale,
  });
  const seatExtras = useSeatExtras(
    dealId,
    canChange && !withheld,
    refusedReasonId,
  );
  const archive = useArchiveRecordAssignment("deal", dealId);
  const colleagueVerbs = (colleague: CommitteeColleague) =>
    canChange && colleague.addedIds.length > 0 ? (
      <IconAction
        label={t("deal.committee.takeOff", { name: colleague.name })}
        icon={<X aria-hidden="true" />}
        reasonId={refusedReasonId}
        pending={archive.isPending}
        onClick={() => {
          for (const id of colleague.addedIds) {
            archive.mutate(id);
          }
        }}
      />
    ) : undefined;
  const drawn = committeeLines(coverage, t, (at, precision) =>
    activityDay(at, precision, locale, zone),
  );
  const foot = committeeFoot(coverage, withheld, t, locale);
  const addSeat: AddSeat | undefined = canCreate
    ? (gap, describedBy) => (
        <AddRelationshipAction
          scope={{ deal_id: dealId }}
          dealCompany={companyId}
          seated={coverage?.stakeholders.map((seat) => seat.contact_id)}
          refusedReasonId={refusedReasonId}
          variant="link"
          icon={<AddSeatIcon />}
          seatRole={gap?.role}
          describedBy={describedBy}
        />
      )
    : undefined;
  return (
    <OverviewCard
      title={t("deal.committee.card")}
      foot={foot?.text}
      footTone={foot?.warn ? "warn" : undefined}
    >
      <CommitteeReading
        coverage={coverage}
        withheld={withheld}
        pending={pending}
        team={team}
        teamPending={assignments.isPending}
        teamUnread={assignments.isError}
        roleLabel={roleLabel}
        wroteOn={(at, precision) => activityDay(at, precision, locale, zone)}
        addSeat={addSeat}
        seatExtras={seatExtras.of}
        colleagueVerbs={colleagueVerbs}
        addColleague={
          canChange && !assignments.isPending && !assignments.isError ? (
            <Button
              variant="link"
              reasonId={refusedReasonId}
              onClick={() => setNaming(true)}
            >
              <AddSeatIcon />
              {t("deal.committee.addColleague")}
            </Button>
          ) : undefined
        }
      />
      <RecordTeamAssign
        open={naming}
        onClose={() => setNaming(false)}
        recordType="deal"
        recordId={dealId}
      />
      {drawn && (
        <CommitteeLines lines={drawn.lines} unreached={drawn.unreached} />
      )}
      <ErrorLine error={archive.error} />
      {seatExtras.dialog}
    </OverviewCard>
  );
}

// The deal's stakeholder edges, keyed by contact. They say whether Margince
// seated the contact, and give each edge's Edit and Remove to a writer.
function useSeatExtras(
  dealId: string,
  mayChange: boolean,
  refusedReasonId: string | undefined,
) {
  const t = useT();
  const { mayEdit, mayRemove } = useEdgeVerbs(refusedReasonId);
  const scope = { deal_id: dealId };
  const removal = useRelationshipRemoval(scope);
  const edges = useQuery({
    queryKey: scopeQueryKey(scope),
    queryFn: () => fetchRelationships(scope),
  });
  const byContact = new Map<string, Relationship[]>();
  for (const edge of edges.data ?? []) {
    if (edge.kind === "deal_stakeholder" && edge.contact_id) {
      byContact.set(edge.contact_id, [
        ...(byContact.get(edge.contact_id) ?? []),
        edge,
      ]);
    }
  }
  const of = (contactId: string, name: string): SeatExtras => {
    const held = byContact.get(contactId) ?? [];
    const several = held.length > 1;
    const verbs = mayChange
      ? held.flatMap((edge) => {
          const role = several ? roleShown(edge, t) : "";
          return [
            mayEdit(edge) && (
              <EditRelationshipAction
                key={`edit-${edge.id}`}
                rel={edge}
                scope={scope}
                refusedReasonId={refusedReasonId}
                label={
                  several ? t("deal.committee.editRole", { role }) : undefined
                }
              />
            ),
            mayRemove(edge) && (
              <IconAction
                key={`remove-${edge.id}`}
                label={
                  several
                    ? t("deal.committee.removeRole", { name, role })
                    : t("deal.committee.takeOff", { name })
                }
                icon={<X aria-hidden="true" />}
                reasonId={refusedReasonId}
                onClick={() => removal.ask(edge)}
                testId="remove-relationship"
              />
            ),
          ].filter(Boolean);
        })
      : [];
    return {
      added: held.some((edge) => edge.source === DEAL_SEATS_SOURCE),
      verbs: verbs.length > 0 ? verbs : undefined,
    };
  };
  return { of, dialog: removal.dialog };
}

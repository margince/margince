// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button, EmptyState } from "../../design-system/atoms";
import { Briefcase, Handshake } from "../../design-system/icons";
import {
  ListPopover,
  type ListPopoverOption,
} from "../../design-system/listpopover";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";
import { routeHash } from "../../lib/router";
// The card shapes this file draws (record-card, co-deal-card,
// co-project-card) are the account rail's own, defined in
// company360.css and companyrailprojects.css. Imported HERE rather than
// relied on from a sibling, for the same reason companyraildeals.tsx gives:
// this file renders wherever it is mounted.
import "../../design-system/recordcard.css";
import "../../components/company360.css";
import "../companies/companyrailprojects.css";
import { useEntityName } from "../../components/entityref";
import type { Project } from "../../components/projectform";
import { problemMessageOf } from "../../lib/problem";
import { useProjectRecord } from "../projects/projectrecord";
import { PhaseBadge } from "../projects/projects";
import { searchProjectReferences } from "../records/recordreferences";
import type { LeadWriter } from "./leads";

// The lead's Deals tab: the deal chosen during qualification once qualified, and the project
// its details name.

type Lead = components["schemas"]["Lead"];

// The deal named by `lead.qualified_deal_id`, read the way every reference to
// a record this page does not own is read: by name only (entityref.tsx), off
// the same cache the Details row's own project reference shares. `isEmpty` is
// true both when the lead carries no deal yet and when the deal it named
// cannot be read (gone, or hidden by row-scope), so a reader gets one settled
// sentence either way, never a raw id or a permission complaint.
function useLeadDealLink(dealId: string | null | undefined) {
  const { name, reading } = useEntityName("deal", dealId);
  const isEmpty = !dealId || reading === "unnamed";
  return { dealId, name, isEmpty };
}

// The same card face the account rail's own deal row wears
// (company360.css's `.co-deal-card`, over `recordcard.css`'s `.record-card`):
// the whole card is the link, and a deal card carries no other control to
// collide with it.
function DealRecordCard({
  dealId,
  name,
}: Readonly<{ dealId: string; name: string }>) {
  return (
    <AppLink
      className="record-card co-deal-card"
      data-icons-still
      href={routeHash({ screen: "deals", id: dealId })}
      aria-label={name}
    >
      <span className="record-card-name">{name}</span>
    </AppLink>
  );
}

// The card, or the empty line an unqualified lead gets instead. Its verb is
// `lead.promote`, the header's own key: qualifying is one action wherever it
// is reached from, so it carries one word everywhere. It is offered while there
// is still a deal to earn, to a reader who may change the lead.
function LeadDealBody({
  lead,
  writer,
  onQualify,
}: Readonly<{ lead: Lead; writer: LeadWriter; onQualify: () => void }>) {
  const t = useT();
  const { dealId, name, isEmpty } = useLeadDealLink(lead.qualified_deal_id);
  if (dealId && name) {
    return <DealRecordCard dealId={dealId} name={name} />;
  }
  if (!isEmpty) {
    return null;
  }
  const earnable =
    !lead.qualified_deal_id && !lead.archived_at && !writer.readOnly;
  return (
    <EmptyState
      glyph={Handshake}
      action={
        earnable && (
          <Button variant="link" onClick={onQualify}>
            {t("lead.promote")}
          </Button>
        )
      }
    >
      {t("lead.rail.deal.empty")}
    </EmptyState>
  );
}

// The project named by `lead.project_id`, read the way the Details row
// already resolves it (`useProjectRecord`, the richer read the composer's
// subject tag shares), since the phase badge needs more than a bare name.
// `isEmpty` follows the same rule as the deal's: no id, or an id that no
// longer resolves, both read as nothing to show.
function useLeadProjectLink(projectId: string | null | undefined) {
  const { project, settled } = useProjectRecord(projectId ?? undefined);
  const isEmpty = !projectId || (settled && !project);
  return { project, isEmpty };
}

// The same card face the deal row wears, with the phase badge sharing the
// name's own row the way the account rail's project row draws it
// (companyrailprojects.css's `.co-project-card`/`.co-project-phase`).
function ProjectRecordCard({ project }: Readonly<{ project: Project }>) {
  return (
    <AppLink
      className="record-card co-project-card"
      data-icons-still
      href={routeHash({ screen: "projects", id: project.id })}
      aria-label={project.name}
    >
      <span className="record-card-name">{project.name}</span>
      <span className="co-project-phase">
        <PhaseBadge phase={project.phase} />
      </span>
    </AppLink>
  );
}

// The card with its Change verb under it, or the empty line a lead with no
// project gets instead, with Attach as its verb. A closed lead keeps the verb,
// refused by the page's sentence.
function LeadProjectBody({
  lead,
  writer,
  reasonId,
}: Readonly<{ lead: Lead; writer: LeadWriter; reasonId?: string }>) {
  const t = useT();
  const { project, isEmpty } = useLeadProjectLink(lead.project_id);
  const pickOffered = Boolean(lead.archived_at) || !writer.readOnly;
  if (isEmpty) {
    return (
      <EmptyState
        glyph={Briefcase}
        action={
          pickOffered && (
            <LeadProjectPick
              lead={lead}
              writer={writer}
              reasonId={reasonId}
              variant="link"
            />
          )
        }
      >
        {t("lead.rail.project.empty")}
      </EmptyState>
    );
  }
  return (
    <>
      {project && <ProjectRecordCard project={project} />}
      {pickOffered && (
        <div className="card-actions">
          <LeadProjectPick lead={lead} writer={writer} reasonId={reasonId} />
        </div>
      )}
    </>
  );
}

// One writer with the details' Project flow, so both send one If-Match.
// Picking is the act: the list closes once stored and stays open on a refusal.
function useProjectPick(lead: Lead, writer: LeadWriter) {
  const t = useT();
  const title = lead.project_id
    ? t("lead.rail.project.change")
    : t("lead.rail.project.attach");
  // THIS write's own outcome, not any write on the lead: the mutation is
  // shared with the details and the ladder.
  const thisWrite =
    writer.patch.variables?.body !== undefined &&
    "project_id" in writer.patch.variables.body;
  const failed = writer.patch.isError && thisWrite;
  return {
    title,
    searchLabel: t("projectLinks.searchLabel"),
    search: searchProjectReferences,
    selected: lead.project_id ?? undefined,
    onPick: (option: ListPopoverOption, done: () => void) => {
      if (option.id === lead.project_id) {
        done();
        return;
      }
      writer.save({ project_id: option.id }, { onSuccess: done });
    },
    pending: writer.patch.isPending,
    error: failed ? problemMessageOf(writer.patch.error, t) : undefined,
  };
}

function LeadProjectPick({
  lead,
  writer,
  reasonId,
  variant,
}: Readonly<{
  lead: Lead;
  writer: LeadWriter;
  reasonId?: string;
  variant?: "link";
}>) {
  const [open, setOpen] = useState(false);
  const pick = useProjectPick(lead, writer);
  return (
    <ListPopover
      {...pick}
      label={pick.title}
      reasonId={reasonId}
      variant={variant}
      open={open}
      onOpenChange={(next) => {
        if (next || !writer.patch.isPending) {
          setOpen(next);
        }
      }}
    />
  );
}

/** The same project search, opened by the details' Edit. */
export function LeadProjectPicker({
  lead,
  writer,
  open,
  onClose,
}: Readonly<{
  lead: Lead;
  writer: LeadWriter;
  open: boolean;
  onClose: () => void;
}>) {
  const pick = useProjectPick(lead, writer);
  return (
    <ListPopover
      {...pick}
      opener="caller"
      open={open}
      onClose={() => {
        if (!writer.patch.isPending) {
          onClose();
        }
      }}
    />
  );
}

/**
 * LeadDealsTab: the deal this lead joined or opened, or the way to qualify, then the
 * project it names, with Attach/Change. A lead earns a deal by being
 * qualified, never by a second create here, so the deal panel's verb is
 * Qualify. It is gone once a deal is named or the lead is closed.
 */
export function LeadDealsTab({
  lead,
  writer,
  onQualify,
  reasonId,
}: Readonly<{
  lead: Lead;
  writer: LeadWriter;
  onQualify: () => void;
  reasonId?: string;
}>) {
  const t = useT();
  return (
    <div className="record-stack">
      <Panel title={t("tab.deals")}>
        <PanelBody>
          <LeadDealBody lead={lead} writer={writer} onQualify={onQualify} />
        </PanelBody>
      </Panel>
      <Panel title={t("lead.rail.project.title")}>
        <PanelBody>
          <LeadProjectBody lead={lead} writer={writer} reasonId={reasonId} />
        </PanelBody>
      </Panel>
    </div>
  );
}

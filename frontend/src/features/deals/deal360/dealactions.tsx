// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { RecordMessenger } from "../../../components/messenger/recordmessenger";
// The deal's verbs. An archived deal's verbs stay, refused, and point at the
// page's sentence about the archive. A verb this reader may not use is
// refused by permission, not state, so it is left out.

import { useCallback, useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { ifMatch, requireVersion } from "../../../api/version";
import {
  useActivityGate,
  writableTarget,
} from "../../../components/activitygate";
import { ArchiveAction } from "../../../components/archive";
import { CopyRecordLink } from "../../../components/copyrecordlink";
import { ExtensionEntries } from "../../../components/extensionentries";
import { LogActivityAction } from "../../../components/logactivity.action";
import { searchBookableContacts } from "../../../components/meetingattendees";
import { MergeAction } from "../../../components/merge";
import { RecordEmailVerb } from "../../../components/recordemail";
import { ShareAction } from "../../../components/share";
import { ActionGlyph } from "../../../design-system/actionicons";
import { Button } from "../../../design-system/atoms";
import { IconAction, VerbWord } from "../../../design-system/iconaction";
import { ListPopover } from "../../../design-system/listpopover";
import { MenuGroup, OverflowMenu } from "../../../design-system/overflowmenu";
import type { RecordPickerCandidate } from "../../../design-system/recordpicker";
import { useTooltip } from "../../../design-system/tooltip";
import { useT } from "../../../i18n";
import { useCanWriteRecord } from "../../../lib/capability";
import { unwrap } from "../../../lib/problem";
import { navigate } from "../../../lib/router";
import { useShortcut } from "../../../lib/shortcuts";
import { useDealCoverage } from "../../../lib/usedealcoverage";
import { useArchiveRefusal } from "../../../lib/writerefusal";
import { archiveDeal } from "../deals.write";
import { CorrectCloseDayAction } from "./correctcloseday";
import { useDealRecipientAddress } from "./usedealrecipient";
import "./deal360.css";
import { AddToShortlistAction } from "../../../components/addtoshortlist";
import { RequestLegalReviewAction } from "./deallegaltab";
import { ReopenAction } from "./dealreopen";
import { MovePipelineAction } from "./movepipeline";

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];

// The shared Email verb every record header carries.
function DealEmailVerb({
  deal,
  disabledReasonId,
  reasonTip,
  disabled,
  keyShortcuts,
  open,
  onOpenChange,
}: Readonly<{
  deal: Deal;
  disabledReasonId?: string;
  reasonTip?: string;
  disabled?: boolean;
  keyShortcuts?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}>) {
  // The same coverage read the readings band and the coverage card already
  // make, served from one cache entry — so asking here costs no request.
  const coverage = useDealCoverage(deal.id, !deal.archived_at);
  const recordAddress = useDealRecipientAddress(coverage);
  return (
    <RecordEmailVerb
      entityType="deal"
      entityId={deal.id}
      // Who a FIRST message on this deal goes to: the champion, else somebody
      // the deal is actually in conversation with, else the first seat. Only
      // ever an offer — the composer fills an empty To field once and never
      // over what the reader typed.
      recordAddress={recordAddress}
      disabledReasonId={disabledReasonId}
      reasonTip={reasonTip}
      disabled={disabled}
      keyShortcuts={keyShortcuts}
      open={open}
      onOpenChange={onOpenChange}
    />
  );
}

function DealArchiveAction({
  deal,
  refusedReasonId,
}: Readonly<{ deal: Deal; refusedReasonId?: string }>) {
  const t = useT();
  const refusedReason = useArchiveRefusal("deal");
  return (
    <ArchiveAction
      requires={{ object: "deal", action: "delete" }}
      archivable={deal.archivable ?? false}
      refusedReason={refusedReason}
      disabledReasonId={refusedReasonId}
      label={t("deal.archive")}
      confirmText={t("deal.archiveConfirm")}
      archivedMessage={t("record.archiveDone", { name: deal.name })}
      archive={() => archiveDeal(deal)}
      invalidate="deals"
      recordKey="deal"
      onArchived={(from) => from.closeOnto({ screen: "deals" })}
    />
  );
}

// The "Merge into…" verb of a deal: folds this deal into another open deal of
// the same account. The server refuses deals of two companies, so the picker
// offers only this account's, and a deal on no account has nobody to merge with.
export function DealMergeAction({
  deal,
  disabledReasonId,
  initialTarget,
}: Readonly<{
  deal: Deal;
  disabledReasonId?: string;
  initialTarget?: RecordPickerCandidate;
}>) {
  const t = useT();
  const companyId = deal.company_id;
  if (!companyId) {
    return null;
  }
  const searchTargets = async (q: string): Promise<RecordPickerCandidate[]> => {
    const data = unwrap(
      await api.GET("/deals", {
        params: {
          query: { q, company_id: companyId, status: "open", limit: 10 },
        },
      }),
      t,
    );
    return data.data.map((candidate) => ({
      id: candidate.id,
      name: candidate.name,
      writable: candidate.writable,
    }));
  };
  return (
    <MergeAction
      requires={{ object: "deal", action: "update" }}
      disabledReasonId={disabledReasonId}
      initialTarget={initialTarget}
      label={t("merge.deal")}
      sourceId={deal.id}
      sourceName={deal.name}
      searchTargets={searchTargets}
      merge={async (targetId) =>
        unwrap(
          await api.POST("/deals/{id}/merge", {
            params: {
              path: { id: deal.id },
              ...ifMatch(requireVersion(deal.version)),
            },
            body: { target_id: targetId },
          }),
          t,
        )
      }
      invalidate="deals"
      recordKey="deal"
      survivorRoute={(targetId) => ({ screen: "deals", id: targetId })}
    />
  );
}

export function DealActions({
  deal,
  openStages,
  pipelineRetired,
  refusedReasonId,
  onEditDetails,
}: Readonly<{
  deal: Deal;
  openStages: Stage[];
  pipelineRetired?: boolean;
  // Opens the drawer that holds every field of the deal and its editors.
  onEditDetails: () => void;
  // The id of the page's one sentence about why this deal takes no changes —
  // archived, or not this caller's to write — and undefined while it does.
  // Every verb the sentence refuses points at that one element instead of
  // printing the same line four times.
  refusedReasonId?: string;
}>) {
  const t = useT();
  const canWrite = useCanWriteRecord("deal", deal);
  const refusedByArchive = deal.archived_at ? refusedReasonId : undefined;
  // The log/task drawer's own state: one drawer with two doors, the same
  // shape companyheaderactions.tsx and leads.tsx keep for the identical pair.
  const [drawer, setDrawer] = useState<"log" | "task" | "call" | null>(null);
  const activity = useActivityGate("deal", writableTarget(deal));
  const logOffered = Boolean(refusedByArchive) || !activity.refusalKey;
  const logPending = !refusedByArchive && activity.pending;
  const [writing, setWriting] = useState(false);
  const logOpen = logOffered && !logPending && !refusedByArchive;
  const logKeys = useShortcut(
    "record.logActivity",
    () => setDrawer("log"),
    logOpen,
  );
  const taskKeys = useShortcut(
    "record.addTask",
    () => setDrawer("task"),
    logOpen,
  );
  const writeKeys = useShortcut(
    "record.writeEmail",
    () => setWriting(true),
    logOpen,
  );
  return (
    <>
      {/* Mail first, then what the reader records about this deal: the same
          two groups, in the same order, that the contact, company and lead
          headers draw. A rep moving between records must not have to re-find
          the verb they just used on the last one. */}
      {logOffered && (
        <DealEmailVerb
          deal={deal}
          disabledReasonId={refusedByArchive}
          disabled={logPending}
          open={writing}
          onOpenChange={setWriting}
          keyShortcuts={writeKeys}
        />
      )}
      <RecordMessenger
        recordType="deal"
        recordId={deal.id}
        name={deal.name}
        disabled={Boolean(deal.archived_at)}
        reasonId={refusedByArchive}
      />
      {logOffered && (
        <>
          <IconAction
            label={t("log.kindCall")}
            word={t("record.verb.call")}
            action="call"
            disabled={logPending}
            reasonId={refusedByArchive}
            onClick={() => setDrawer("call")}
          />
          <DealBookMeeting
            dealId={deal.id}
            companyId={deal.company_id ?? undefined}
            companyWithheld={Boolean(
              deal.masked_fields?.includes("company_id"),
            )}
            allowed={logOpen}
            pending={logPending}
            reasonId={refusedByArchive}
          />
          <IconAction
            label={t("log.title")}
            word={t("record.verb.log")}
            action="logActivity"
            disabled={logPending}
            reasonId={refusedByArchive}
            keyShortcuts={logKeys}
            onClick={() => setDrawer("log")}
          />
        </>
      )}
      <ExtensionEntries
        slot="record_header.deal"
        record={{ type: "deal", id: deal.id }}
      />
      <ExtensionEntries slot="record_mark.deal" />
      {drawer && (
        <LogActivityAction
          entityType="deal"
          entityId={deal.id}
          askedKind={drawer === "log" ? undefined : drawer}
          openOnMount
          onClose={() => setDrawer(null)}
        />
      )}
      {/* Behind the overflow, every verb but the mail: editing a deal,
          handing a link to somebody outside the workspace, reopening a
          closed one and archiving it each want a whole line rather than a
          place in a row — the header carries identity and the one verb a
          reader reaches for. Archive goes last, farthest from the press
          that opened the menu. */}
      <OverflowMenu
        label={t("record.moreActions")}
        word={t("record.verb.more")}
        glyphs="action"
      >
        <MenuGroup>
          {logOffered && (
            <Button
              action="addTask"
              disabled={logPending}
              reasonId={refusedByArchive}
              onClick={() => setDrawer("task")}
              aria-keyshortcuts={taskKeys}
            >
              {t("log.addTask")}
            </Button>
          )}
          {canWrite && (
            <Button action="edit" onClick={onEditDetails}>
              {t("deal.editDetails")}
            </Button>
          )}
          <RequestLegalReviewAction deal={deal} />
        </MenuGroup>
        <MenuGroup>
          <MovePipelineAction deal={deal} />
          {canWrite && (
            <ClosedDealActions
              deal={deal}
              openStages={openStages}
              pipelineRetired={pipelineRetired}
              refusedReasonId={refusedReasonId}
            />
          )}
        </MenuGroup>
        <MenuGroup>
          {canWrite && (
            <ShareAction
              recordType="deal"
              recordId={deal.id}
              disabledReasonId={refusedReasonId}
            />
          )}
          <CopyRecordLink route={{ screen: "deals", id: deal.id }} />
          <AddToShortlistAction entityType="deal" entityId={deal.id} />
        </MenuGroup>
        {canWrite && !deal.archived_at && (
          <LiveDealAdminActions deal={deal} refusedReasonId={refusedReasonId} />
        )}
      </OverflowMenu>
    </>
  );
}

// Reopen answers a closed deal, so an open one has no reason to be told about
// it. An archived closed deal keeps it, refused: the reader came asking
// whether this can come back.
function ClosedDealActions({
  deal,
  openStages,
  pipelineRetired,
  refusedReasonId,
}: Readonly<{
  deal: Deal;
  openStages: Stage[];
  pipelineRetired?: boolean;
  refusedReasonId?: string;
}>) {
  if (deal.status !== "won" && deal.status !== "lost") return null;
  return (
    <>
      <CorrectCloseDayAction deal={deal} disabledReasonId={refusedReasonId} />
      <ReopenAction
        dealId={deal.id}
        dealVersion={deal.version}
        openStages={openStages}
        pipelineRetired={pipelineRetired}
        disabledReasonId={refusedReasonId}
      />
    </>
  );
}

function LiveDealAdminActions({
  deal,
  refusedReasonId,
}: Readonly<{ deal: Deal; refusedReasonId?: string }>) {
  return (
    <>
      <MenuGroup>
        <DealMergeAction deal={deal} disabledReasonId={refusedReasonId} />
      </MenuGroup>
      <MenuGroup>
        {deal.archivable && (
          <DealArchiveAction deal={deal} refusedReasonId={refusedReasonId} />
        )}
      </MenuGroup>
    </>
  );
}

// Meet books with one of the account's contacts, through that contact's own
// booking screen. A deal on no company has nobody to book with yet.
function DealBookMeeting({
  dealId,
  companyId,
  companyWithheld,
  allowed,
  pending,
  reasonId,
  reasonTip,
}: Readonly<{
  dealId: string;
  companyId?: string;
  companyWithheld: boolean;
  allowed: boolean;
  pending: boolean;
  reasonId?: string;
  /** The sentence `reasonId` names, for the verb's tooltip. */
  reasonTip?: string;
}>) {
  const t = useT();
  // Held across renders, because a new search function drops the answer the
  // open panel has already listed.
  const search = useCallback(
    (term: string) => searchBookableContacts(companyId ?? "", term),
    [companyId],
  );
  const name = t("scheduling.bookContact");
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(name);
  if (!allowed || !companyId) {
    // A refusal the page already states wins; otherwise the missing company
    // is the one thing standing between the reader and a booking.
    const noCompany = !reasonId && !companyId;
    const why = noCompany
      ? t(
          companyWithheld
            ? "deal.meetCompanyWithheld"
            : "deal.meetNeedsCompany",
        )
      : undefined;
    return (
      <IconAction
        label={name}
        word={t("record.verb.meet")}
        action="bookMeeting"
        disabled={pending || !companyId}
        reasonId={reasonId}
        reason={why}
        reasonTip={reasonTip}
      />
    );
  }
  // The picker's face is a bare glyph, so its anchor shows the verb's name.
  return (
    <span ref={ref} {...trigger}>
      <ListPopover
        label={
          <>
            <ActionGlyph action="bookMeeting" />
            <VerbWord word={t("record.verb.meet")} label={name} />
          </>
        }
        title={name}
        searchLabel={t("scheduling.bookPickContact")}
        search={search}
        listOnOpen
        none={t("scheduling.bookNobody")}
        empty={t("scheduling.bookNoMatch")}
        onPick={(contact, done) => {
          done();
          navigate(
            { screen: "book", id: `contact-${contact.id}` },
            new Map([["deal", dealId]]),
          );
        }}
      />
      {tip}
    </span>
  );
}

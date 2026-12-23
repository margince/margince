import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useEmployerSummary } from "../../components/contactemployersummary";
import {
  LatestInboundLine,
  useLatestInbound,
} from "../../components/latestinbound";
import { MeetingBriefDrawer } from "../../components/meetingbrief";
import { ViewOnly } from "../../components/viewonly";
import { QueryStates } from "../../design-system/querystates";
import { RecordTabs } from "../../design-system/recordtabs";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { RecordView } from "../../design-system/recordview";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { useDealReviewHref } from "../../lib/leaddealreview";
import { leadIdentityName } from "../../lib/leadname";
import {
  ACTION_PARAM,
  QUALIFY_ACTION,
  REVIEW_DEAL_ACTION,
} from "../../lib/leads.address";
import { useBriefedMeeting } from "../../lib/meetingbrief.address";
import { useOpenEmail } from "../../lib/openemail";
import { unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
import { leadBand } from "./leadband";
import { LeadCompanyOffer } from "./leadcompany";
import { LeadDetails } from "./leaddetails";
import { useLeadRenameSave } from "./leadedit";
import { LeadPulse, LeadSubtitle } from "./leadheader";
import { LeadHistoryTab, LeadLatestInbound } from "./leadhistory";
import { LeadDealsTab } from "./leadraillinks";
import { LeadStageChip } from "./leadstagechip";
import { LeadHistoryTimeline } from "./leadtimeline";
import "./leads.css";

import { LeadActions, LeadDialogs } from "./leads.actions";
// Leads (B-EP09.10a/b): visually SEGREGATED from the contact graph — the
// lead surface is accent-tinted, lead detail is its own screen (never
// contact.html — gap §3.5), and promote is eligibility-gated. Lead score is
// lead-local; the ≥60 / 40–59 / <40 colour thresholds are pinned by test.
// Search/filter/sort/pagination (P-14), the rich create modal (P-15), the
// If-Match edit form (P-1), and the dedupe view-existing link (P-16) are
// wired in here the same way as contacts (contacts.tsx) — the Promote button
// and score/status/company badges on the lead 360 stay exactly as they
// were. Status-change and score-override are Phase 4, not surfaced here.
import { LeadOverviewPane } from "./leads.overview";
import { useLeadPatch } from "./leads.patch";
import { usePromotionRecord } from "./leads.promotion";

export type Lead = components["schemas"]["Lead"];

export type UpdateLeadRequest = components["schemas"]["UpdateLeadRequest"];

import { RecordGone } from "../../components/recordgone";
import { leadKey, leadWriteKeys } from "../../lib/leadkeys";
import type { RecordTabId } from "../../lib/recordtaborder";
import { useViewerZone } from "../../lib/viewerzone";
import { useAddressedTab } from "../records/recordtab";

/**
 * The shared write, as the panels that call it see it: the mutation's STATE
 * (pending, refused, what it carried) and the two ways to start one. Handed
 * over as one object rather than as a mutation plus a loose function, so no
 * caller can reach past `save` to `mutate` and skip the version it stamps.
 */
export type LeadWriter = ReturnType<typeof useLeadPatch>;

const LEAD_TABS = [
  "overview",
  "history",
  "deals",
] as const satisfies readonly RecordTabId[];

// The lead-360's "overview" pane, split out of LeadScreen so the tab switch
// doesn't push the render-prop closure over the cognitive-complexity budget.
// Every prop here is a value already resolved (or owned as local state) by
// LeadScreen — no new fetches, no behavior change from the pre-tab layout;
// the promote modal's open/trigger/note state stays lifted in the parent so
// it survives a tab switch away and back.
// The status ladder climbs a few seconds AFTER a logged touch: the workflow
// runs off the outbox, in the worker, not inside the POST. Without a delayed
// re-read the stepper keeps the old status until a manual reload — which
// reads as "logging did nothing". Three staggered re-reads cover the
// relay+workflow latency without polling forever; unmounting cancels them.
function useLadderRefresh(id: string): () => void {
  const queryClient = useQueryClient();
  const timers = useRef<number[]>([]);
  useEffect(
    () => () => {
      for (const timer of timers.current) {
        window.clearTimeout(timer);
      }
    },
    [],
  );
  return () => {
    for (const delay of [1500, 4000, 8000]) {
      timers.current.push(
        window.setTimeout(() => {
          for (const key of leadWriteKeys(id)) {
            queryClient.invalidateQueries({ queryKey: key });
          }
        }, delay),
      );
    }
  };
}

/**
 * One lead's page, with the record in hand.
 *
 * Split from `LeadScreen` because the page's ONE write is a hook and the lead
 * it writes only exists inside the query gate: a hook cannot be called from a
 * render prop, and moving the mutation above the gate would have it guarding a
 * record it had not read yet.
 */
function LeadRecord({
  lead,
  id,
  action,
}: Readonly<{ lead: Lead; id: string; action: string | null }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const queryClient = useQueryClient();
  const refreshAfterTouch = useLadderRefresh(id);
  // The one instant every reading on the page is made at. A lead has no
  // server `as_of`, and the page remounts per lead (`key`), so it is fresh.
  const [asOf] = useState(() => new Date().toISOString());
  // ONE sentence about this lead being closed, minted here and pointed at by
  // every control the closure refuses (ADR-0108 §6).
  const terminalReasonId = useId();
  const [tab, setTab] = useAddressedTab("leads", id, LEAD_TABS);
  // The overview reads the whole history, not whatever the History tab's own
  // filter has narrowed. A gap that said "your move" because the reader had
  // hidden emails would be false.
  const threadQuery = useRecordTimeline("lead", id);
  const [openEmail, setOpenEmail, emailFocus] = useOpenEmail();
  const [briefedMeeting, openBrief] = useBriefedMeeting();
  const [pressed, setPressed] = useState<"qualify" | "disqualify" | null>(null);
  const reviewDeal = useDealReviewHref(lead);
  const { replaceDial } = useAddressWriters();
  // A refresh can withdraw a suggestion while the seller is typing.
  useEffect(() => {
    if (action === REVIEW_DEAL_ACTION && reviewDeal) {
      replaceDial(ACTION_PARAM, QUALIFY_ACTION);
    }
  }, [action, reviewDeal, replaceDial]);
  const addressed =
    action === QUALIFY_ACTION && !lead.archived_at ? "qualify" : null;
  const dialog = pressed ?? addressed;
  // The address goes with it, or Back would reopen what the reader closed.
  const closeDialog = () => {
    setPressed(null);
    replaceDial(ACTION_PARAM, undefined);
  };
  // What the last qualify did, said once: the contact and, when one was
  // opened, the deal. The page stays (ADR-0119) and the outcome panel below
  // carries the links on, so this is the confirmation rather than the record —
  // which is what `useToast` is, withdrawing itself instead of sitting in the
  // column as a second, permanent copy of the same news.
  const toast = useToast();
  // A promoted lead keeps its page (ADR-0119/A170). It no longer redirects to
  // the contact: the redirect said the lead had ceased to exist, which is
  // untrue of a record this product keeps, audits and can reverse — and it
  // left the reversal with nowhere to start from. The page reads the
  // promotion off its own audit row and says what happened.
  const promotion = usePromotionRecord(id, Boolean(lead.promoted_contact_id));
  const writer = useLeadPatch(lead, id, () => {
    for (const key of leadWriteKeys(id)) {
      queryClient.invalidateQueries({ queryKey: key });
    }
  });
  // The header's composer, lifted here so the overview's "Answer" row opens
  // the SAME one rather than a copy of it (RecordEmailVerb's own controlled
  // mode).
  const [composing, setComposing] = useState(false);
  const latest = useLatestInbound("lead", lead.id);
  const rename = useLeadRenameSave(lead);
  const company = useEmployerSummary(lead.company_id).data;

  return (
    <RecordView
      avatarKind="lead"
      aside={<LeadDetails lead={lead} writer={writer} />}
      name={leadIdentityName(lead) || t("lead.unnamed")}
      avatarBadge={company?.archived_at ? null : company?.logo_url}
      rename={{
        label: t("create.fullName"),
        value: lead.full_name ?? "",
        canEdit: !writer.readOnly,
        readOnlyReason: writer.readOnlyReason,
        onSave: rename,
      }}
      identity={lead.id}
      nameBadge={<LeadSubtitle lead={lead} />}
      meta={<LeadCompanyOffer lead={lead} />}
      // A reader has to know this is a prospect and not a contact before they
      // read anything else about them.
      pulse={
        <>
          <LeadPulse
            lead={lead}
            stage={
              <LeadStageChip
                lead={lead}
                writer={writer}
                terminalReasonId={terminalReasonId}
                asOf={asOf}
                onQualify={() => setPressed("qualify")}
                onDisqualify={() => setPressed("disqualify")}
              />
            }
          />
          <ViewOnly
            kind="lead"
            record={lead}
            name={leadIdentityName(lead) || t("lead.unnamed")}
            reasonId={terminalReasonId}
          />
        </>
      }
      latest={
        tab !== "overview" && (
          <LatestInboundLine
            latest={latest}
            onOpen={() => setTab("overview")}
          />
        )
      }
      actions={
        <LeadActions
          lead={lead}
          id={id}
          writer={writer}
          terminalReasonId={terminalReasonId}
          refusedReasonId={writer.readOnly ? terminalReasonId : undefined}
          onQualify={() => setPressed("qualify")}
          onDisqualify={() => setPressed("disqualify")}
          onLogged={refreshAfterTouch}
          emailOpen={composing}
          onEmailOpenChange={setComposing}
        />
      }
      // The shell stamps timeline rows in this zone. The viewer's own is the
      // default for a prospect. A lead carries no workspace location of its
      // own to prefer over where the reader is.
      zone={readerZone}
      band={leadBand({ writer })}
      // The same strip every record in the product carries. It is a place a reader
      // navigates, drawn as a rule with the open body underlined, rather than
      // a pill that offers a setting.
      overviewOpen={tab === "overview"}
      tabs={
        <RecordTabs
          options={LEAD_TABS}
          value={tab}
          onChange={setTab}
          keepPlace
          labels={{
            overview: t("tab.overview"),
            deals: t("tab.deals"),
            history: t("tab.history"),
          }}
          // Counted only once the whole history is in hand: a cut page's
          // length is not how many rows the lead has.
          counts={
            threadQuery.isSuccess && !threadQuery.hasNextPage
              ? { history: threadQuery.activities.length }
              : undefined
          }
        />
      }
    >
      {tab === "overview" && (
        <LeadLatestInbound latest={latest} leadId={lead.id}>
          <LeadOverviewPane
            lead={lead}
            id={id}
            writer={writer}
            promotion={promotion}
            terminalReasonId={terminalReasonId}
            thread={threadQuery}
            asOf={asOf}
            onOpenEmail={setOpenEmail}
            onLogged={refreshAfterTouch}
          />
        </LeadLatestInbound>
      )}
      {tab === "deals" && (
        <LeadDealsTab
          lead={lead}
          writer={writer}
          onQualify={() => setPressed("qualify")}
          reasonId={writer.readOnly ? terminalReasonId : undefined}
        />
      )}
      <LeadDialogs
        lead={lead}
        dialog={dialog}
        onClose={closeDialog}
        onQualified={(done, dealId) => {
          closeDialog();
          toast.show(done);
          // "Qualify and open deal" opens it: the next step is on the deal,
          // and the lead it came from is now read-only.
          if (dealId) {
            navigate({ screen: "deals", id: dealId });
          }
        }}
      />
      {tab === "history" && (
        <>
          <LeadHistoryTimeline lead={lead} thread={threadQuery} asOf={asOf} />
          <LeadHistoryTab lead={lead} onOpenEmail={setOpenEmail} />
        </>
      )}
      {/* One drawer over the lead, whichever tab is open: the Overview
          call's own thread and the History tab's rows both open into it. */}
      <OpenEmailDrawer
        activityId={openEmail}
        zone={readerZone}
        focus={emailFocus}
        onClose={() => setOpenEmail(null)}
      />
      {/* The contact page's meeting brief, opened by the same address. */}
      <MeetingBriefDrawer
        activityId={briefedMeeting}
        open={briefedMeeting !== null}
        onClose={() => openBrief(null)}
        onOpenEmail={setOpenEmail}
      />
    </RecordView>
  );
}

export function LeadScreen({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const [params] = useUrlParams();
  const action = params.get(ACTION_PARAM) ?? null;
  const reviewing = action === REVIEW_DEAL_ACTION;
  const leadQuery = useQuery({
    refetchOnMount: !reviewing,
    queryKey: leadKey(id),
    queryFn: async ({ signal }) => {
      return unwrap(
        await api.GET("/leads/{id}", {
          signal,
          params: { path: { id } },
        }),
      );
    },
  });

  const { refetch } = leadQuery;
  const [verified, setVerified] = useState<Lead>();
  if (!reviewing && verified) setVerified(undefined);
  // A review link can target a fresh cache entry while this screen stays mounted.
  useEffect(() => {
    if (!reviewing) return;
    let current = true;
    void refetch({ cancelRefetch: false }).then((result) => {
      if (current && result.isSuccess && result.data.id === id)
        setVerified(result.data);
    });
    return () => {
      current = false;
    };
  }, [reviewing, id, refetch]);
  const lead = leadQuery.data;
  return (
    <div className="wrap lead-surface">
      <QueryStates
        keep
        query={leadQuery}
        pendingLabel={t("nav.leads")}
        gone={<RecordGone kind="lead" />}
      >
        {lead && (
          // Keyed by lead: every piece of page state below — the open dialog,
          // the tab, a half-typed score override — is about THIS lead, and
          // this screen stays mounted from one to the next.
          <LeadRecord
            key={lead.id}
            lead={lead}
            id={id}
            action={reviewing && verified !== lead ? null : action}
          />
        )}
      </QueryStates>
    </div>
  );
}

export { promoteEligible } from "./leadpresentation";
export { LeadsScreen } from "./leads.list";
export { archivedMark } from "./leadstanding";

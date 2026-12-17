import { ReceiptText } from "lucide-react";
import { useContext, useId } from "react";
import type { components } from "../../api/schema";
import { ChannelPanel } from "../../components/channelpanel";
import { Badge, Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../../design-system/overviewcard";
import { activityDayNearYear } from "../../format/activitywhen";
import { taskDueOnDay, taskDueZone } from "../../format/calendarday";
import { formatMoney } from "../../format/format";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import { attachmentHref } from "../../lib/attachmentlink";
import { useCanWriteRecord } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import { navigate } from "../../lib/router";
import { useReadsOnly } from "../../lib/setasidewords";
import { tasksPeek } from "../../lib/standingpeeks";
import { useViewerZone } from "../../lib/viewerzone";
import { dealRoleLabel } from "../records/record360";
import { DealApprovals } from "./deal360/dealapprovals";
import { DealBrief } from "./deal360/dealbrief";
import { DealCommitmentsCard } from "./deal360/dealcommitments";
import { DealCommitteeCard } from "./deal360/dealcommitteecard";
import { DealFactsCard } from "./deal360/dealfactscard";
import { DealFocusCard } from "./deal360/dealfocus";
import { useDealLines } from "./deal360/deallinestotal";
import { DealLinksCard } from "./deal360/deallinkscard";
import { DealMarginceChangesCard } from "./deal360/dealmarginchanges";
import { offerRow, otherOpenTaskRows } from "./deal360/dealoverviewrows";
import { DealProductsCard } from "./deal360/dealproducts";
import { DealRoomCard } from "./deal360/dealroomcard";
import type { DealStandingInputs } from "./deal360/dealstanding";
import { DealEditContext } from "./dealedit";
import type { Deal, Offer } from "./deals";
import { StartDeliveryPrompt } from "./dealstartdelivery";
import { DealStatusCardPanel, unreadHead } from "./dealstatus";
import "./deal360/deal360.css";

type Approval = components["schemas"]["Approval"];

function countRows(
  offers: readonly unknown[] | undefined,
  proposals: readonly unknown[] | undefined,
): number {
  return (offers?.length ?? 0) + (proposals?.length ?? 0);
}

type Proposal = components["schemas"]["DealAdviceProposal"];

// A proposal sent as a mail attachment is its own kind of row. It is listed
// beside the native offers and opens the file that went out.
function ProposalRows({
  proposals,
  asOf,
}: Readonly<{ proposals?: readonly Proposal[]; asOf?: string }>) {
  const t = useT();
  const zone = useViewerZone();
  const locale = useLocale().locale;
  return (proposals ?? []).map((proposal) => (
    <OverviewRow
      key={proposal.attachment_id}
      title={
        <a
          className="deal-offer-open"
          href={attachmentHref(proposal.attachment_id)}
          download={proposal.filename}
        >
          {proposal.filename}
        </a>
      }
      sub={t("deal.facts.proposalSent", {
        date: activityDayNearYear(
          proposal.sent_at,
          proposal.sent_precision,
          locale,
          zone,
          new Date(asOf ?? proposal.sent_at),
        ),
      })}
    />
  ));
}

// Exported so a render test can reach the refusal state directly. Whether the
// New-offer link is refused depends on its props alone.
export function OffersPanel({
  offers,
  creating,
  refusal,
  locale,
  dealCurrency,
  refusedReasonId,
  fromLines,
  proposals,
  inputsAsOf,
  onCreate,
}: Readonly<{
  inputsAsOf?: string;
  offers: readonly Offer[] | undefined;
  // Proposals that went out as a mail attachment. They are not native offers,
  // so each is its own row that opens the sent file.
  proposals?: readonly components["schemas"]["DealAdviceProposal"][];
  creating: boolean;
  refusal?: string;
  locale: Locale;
  // An offer is written in the deal's currency, so a deal nobody has priced
  // has nothing to write one in. Null refuses the control and says why. It
  // never creates an offer in a currency the code chose.
  dealCurrency: string | null;
  // The id of the page's sentence about why the deal takes no changes, when
  // it does not. The server hangs a new offer off the deal through the deal's
  // own write gate. So the control is refused by the same fact as Edit.
  refusedReasonId?: string;
  // A deal priced from its lines makes an offer from them, at this revision,
  // once every line has a quantity and a price. Absent for any other deal.
  fromLines?: { revision: number; currency: string | null; complete: boolean };
  // Absent for a reader who may not write the deal: no New offer is drawn.
  onCreate?: (currency: string, fromRevision?: number) => void;
}>) {
  const t = useT();
  const zone = useViewerZone();
  const currencyReasonId = useId();
  const rowCount = countRows(offers, proposals);
  const currency = fromLines ? fromLines.currency : dealCurrency;
  // The sentence for an unpriced deal closes the card, so the link keeps its
  // place beside the title; the refused link points at it.
  const needsCurrency =
    !currency || (fromLines !== undefined && !fromLines.complete);
  return (
    <OverviewCard
      title={t("deal.offers")}
      action={
        onCreate && (
          <Button
            variant="link"
            // A refused control points at its reason, which outranks `pending`.
            // `pending` holds a second press until the first create is drawn.
            // An empty code is as absent as a null one: Intl throws on it.
            pending={creating}
            reasonId={
              refusedReasonId ?? (needsCurrency ? currencyReasonId : undefined)
            }
            onClick={() => {
              if (currency) {
                onCreate(currency, fromLines?.revision);
              }
            }}
          >
            {t("deal.newOffer")}
          </Button>
        )
      }
      glyph={ReceiptText}
      empty={offers && !proposals?.length ? t("deal.offersEmpty") : undefined}
      foot={
        onCreate && needsCurrency ? (
          <span id={currencyReasonId}>
            {fromLines
              ? t("deal.offerNeedsCompleteLines")
              : t("deal.offerNeedsCurrency")}
          </span>
        ) : refusal ? (
          <ErrorLine>{refusal}</ErrorLine>
        ) : undefined
      }
    >
      {rowCount > 0 && (
        <OverviewList>
          <ProposalRows proposals={proposals} asOf={inputsAsOf} />
          {offers?.map((offer) => {
            const row = offerRow(offer, t, locale, zone);
            return (
              <OverviewRow
                key={row.id}
                title={
                  <button
                    type="button"
                    className="deal-offer-open"
                    onClick={() => navigate({ screen: "offers", id: row.id })}
                  >
                    {row.title}
                  </button>
                }
                sub={row.sub}
                right={<Badge>{row.statusLabel}</Badge>}
              />
            );
          })}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

// The deal's Overview: the Focus card, then the cards in two columns. Apart
// from DealScreen so the tab switch does not push the screen's render closure
// over the cognitive-complexity budget.
export function DealOverviewPane({
  inputs,
  creatingOffer,
  createRefusal,
  locale,
  onCreateOffer,
  readOnly,
  readOnlyReason,
  refusedReasonId,
  onOpenEmail,
  onOpenTab,
  threadComplete,
  dealApprovals,
  onDecide,
}: Readonly<{
  // What the Focus card reads, and the ladder's write path.
  inputs: DealStandingInputs;
  creatingOffer: boolean;
  // Why the last New offer failed, until the next one is pressed.
  createRefusal?: string;
  locale: Locale;
  onCreateOffer: (currency: string, fromRevision?: number) => void;
  /** Whether the deal takes no field write at all: archived, or not this
   * caller's to write. This is not `advanceRefused`, which also refuses a
   * closed deal: correcting the brief of a deal won last week is an ordinary
   * edit the server accepts. */
  readOnly: boolean;
  /** Why the deal takes no changes, said in the Focus card in place of the
   * verbs this reader may not take. */
  readOnlyReason?: string;
  /** The id of the page's sentence about why this deal takes no changes, or
   * undefined while it does. */
  refusedReasonId?: string;
  // Opens a cited message in the page's own email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
  // Switches the page to another of the deal's tabs.
  onOpenTab: (tab: "room" | "history") => void;
  // Whether the thread read holds every row. A count of tasks off a page
  // with more behind it would be a floor the bar cannot mark. So it is left
  // out until then.
  threadComplete: boolean;
  // The deal's pending approvals, answered in place under the Focus card.
  dealApprovals: Approval[];
  onDecide: (input: {
    approvalId: string;
    verdict: "approve" | "reject";
  }) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const { deal, offers, coverage, activities, card } = inputs;
  // A reader the server would refuse every change to is offered none of them.
  const canWrite = useCanWriteRecord("deal", deal);
  const viewOnly = useReadsOnly("deal", deal);
  const lines = useDealLines(deal.id).data;
  // The task the bar names is not one of the others.
  const shown = (card?.next?.evidence ?? []).flatMap((row) =>
    row.activity_id ? [row.activity_id] : [],
  );
  const others = otherOpenTaskRows(activities, shown);
  const more = threadComplete
    ? {
        count: others.length,
        onOpen: () => onOpenTab("history"),
        peek: tasksPeek(
          others.map((row) => ({
            id: row.id,
            subject: row.subject ?? t("task.untitled"),
            dueAt: row.due_at,
            dueHasTime: row.due_has_time,
            dueIntent: row.due_intent,
            overdue: row.due_at
              ? Date.parse(
                  taskDueOnDay(
                    row.due_at,
                    row.due_has_time,
                    row.due_intent,
                    taskDueZone(row.due_has_time, zone, companyZone),
                  ),
                ) < Date.parse(inputs.asOf)
              : false,
          })),
          { t, plural, locale, zone, companyZone },
          others.length,
          () => onOpenTab("history"),
        ),
      }
    : undefined;
  return (
    <>
      {/* A won deal's hand-over to delivery sits where the deal opens, so
          the reader who just won it meets the offer first. */}
      <StartDeliveryPrompt deal={deal} />
      {/* The server refuses an archived deal's status card, so its reading
          is the records' own and nothing model-written is claimed. */}
      {deal.archived_at ? (
        <DealFocusCard
          head={unreadHead(deal, t)}
          move={{ about: [] }}
          inputs={inputs}
          more={more}
          readOnly
          onOpenEmail={onOpenEmail}
          onOpenHistory={() => onOpenTab("history")}
        />
      ) : (
        <DealStatusCardPanel
          deal={deal}
          onOpenEmail={onOpenEmail}
          viewOnly={viewOnly}
          renderFocus={(head, move) => (
            <DealFocusCard
              head={head}
              move={move}
              inputs={inputs}
              more={more}
              statement={readOnly ? readOnlyReason : undefined}
              onOpenEmail={onOpenEmail}
              onOpenHistory={() => onOpenTab("history")}
            />
          )}
        />
      )}
      {!deal.archived_at && <DealFactsCard inputs={inputs} />}
      <DealApprovals approvals={dealApprovals} decide={onDecide} />
      <div className="deal-overview-grid">
        <div className="deal-overview-column">
          <OffersPanel
            offers={offers}
            proposals={card?.evidence?.proposals}
            inputsAsOf={inputs.asOf}
            creating={creatingOffer}
            refusal={createRefusal}
            locale={locale}
            dealCurrency={deal.currency ?? null}
            refusedReasonId={refusedReasonId}
            fromLines={
              lines?.mode === "lines"
                ? {
                    revision: lines.commercial_revision,
                    currency: lines.currency ?? null,
                    complete: lines.complete,
                  }
                : undefined
            }
            onCreate={canWrite ? onCreateOffer : undefined}
          />
          {!deal.archived_at && (
            <DealCommitmentsCard dealId={deal.id} onOpenEmail={onOpenEmail} />
          )}
          {!deal.archived_at && (
            <DealCommitteeCard
              dealId={deal.id}
              ownerId={deal.owner_id}
              coverage={coverage.coverage}
              withheld={coverage.withheld}
              pending={coverage.pending}
              refusedReasonId={refusedReasonId}
              canWrite={canWrite}
              roleLabel={(role) => dealRoleLabel(role, t)}
            />
          )}
          <DealLinksCard deal={deal} />
        </div>
        <div className="deal-overview-column">
          <DealBriefCard deal={deal} readOnly={readOnly} />
          {!deal.archived_at && (
            <DealProductsCard
              dealId={deal.id}
              currency={deal.currency ?? null}
              typedAmount={
                deal.amount_minor != null && deal.currency
                  ? formatMoney(deal.amount_minor, deal.currency, locale)
                  : null
              }
              refusedReasonId={refusedReasonId}
              canWrite={canWrite}
            />
          )}
          <DealRoomCard dealId={deal.id} onOpen={() => onOpenTab("room")} />
          <ChannelPanel
            recordType="deal"
            recordId={deal.id}
            canEdit={!readOnly}
          />
          <DealMarginceChangesCard dealId={deal.id} canWrite={canWrite} />
        </div>
      </div>
    </>
  );
}

// The brief writes through the page's own deal edit. `readOnly` is the
// record's write refusal, not the advance verb's.
function DealBriefCard({
  deal,
  readOnly,
}: Readonly<{ deal: Deal; readOnly: boolean }>) {
  const edit = useContext(DealEditContext);
  return (
    <DealBrief
      brief={deal.description}
      byModel={deal.ai_written_fields?.includes("description")}
      edit={readOnly ? undefined : edit}
    />
  );
}

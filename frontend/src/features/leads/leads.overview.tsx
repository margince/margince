import type { RecordTimeline } from "../../design-system/recordtimeline";
import { useT } from "../../i18n";
import {
  LeadInquiryCard,
  LeadKnowCard,
  LeadQualifyPreviewCard,
} from "./leadcards";
import { LeadFocusCard } from "./leadfocus";
import { focusShowsReview } from "./leadfocusmap";
import type { Lead, LeadWriter } from "./leads";
import type { PromotionRecord } from "./leads.promotion";
import { LeadScoreCard } from "./leads.score";

export function LeadOverviewPane({
  lead,
  id,
  writer,
  promotion,
  terminalReasonId,
  thread,
  asOf,
  onOpenEmail,
  onLogged,
}: Readonly<{
  lead: Lead;
  id: string;
  writer: LeadWriter;
  promotion: PromotionRecord;
  terminalReasonId: string;
  // The lead's unfiltered activity page. A filter is a view of the History
  // tab, and a reading over a narrowed page would be false.
  thread: RecordTimeline;
  // The instant the page read the lead at; every reading here is made at it.
  asOf: string;
  onOpenEmail: (activityId: string) => void;
  onLogged?: () => void;
}>) {
  const t = useT();
  return (
    <>
      <LeadFocusCard
        lead={lead}
        writer={writer}
        thread={thread}
        asOf={asOf}
        onLogged={onLogged}
        onOpenEmail={onOpenEmail}
      />
      <div className="lead-cards">
        <div className="lead-cards-stack">
          <LeadScoreCard
            lead={lead}
            writer={writer}
            terminalReasonId={terminalReasonId}
          />
          <LeadKnowCard
            id={id}
            offered={Boolean(lead.archived_at) || !writer.readOnly}
            readOnlyReason={writer.readOnlyReason}
            reasonId={writer.readOnly ? terminalReasonId : undefined}
          />
        </div>
        <div className="lead-cards-stack">
          <LeadInquiryCard
            lead={lead}
            thread={thread}
            reviewShown={focusShowsReview(lead, t)}
            onOpenEmail={onOpenEmail}
          />
          <LeadQualifyPreviewCard lead={lead} promotion={promotion} />
        </div>
      </div>
    </>
  );
}

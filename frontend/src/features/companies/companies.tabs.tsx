import type { OpenReceipt } from "../../components/citations";
import type { useTaskUpdate } from "../../components/taskactions";
import { Card, Skeleton } from "../../design-system/atoms";
import { Panel } from "../../design-system/panel";
import { useT } from "../../i18n";
import type { CompanyTab } from "../../lib/companytab";
import { HostedTask } from "../../lib/hostedwindows";
import type { Company, Company360View } from "./companies";
import { DealsCard, type SuggestionAction } from "./company360";
import { CompanyNewDealAction } from "./companyactions";
import { CompanyContractState, CompanyLastOffer } from "./companycommercial";
import { CompanyProjectsPanel } from "./companyprojects";
import { CompanyTaskList } from "./companytasklist";
import "../../components/company360.css";
import "./companytabs.css";

// CompanyDealsAndTasksTabs holds both new tab bodies plus the modal either
// can open. It lives apart from CompanyPage to keep that render legible: the
// two tabs are mutually exclusive and share nothing but the record.
export function CompanyDealsAndTasksTabs({
  tab,
  company,
  view,
  loading,
  failed,
  openTaskId,
  onOpenTask,
  onOpenRecord,
  onOpenReceipt,
  onOpenEmail,
  onPrepareMeeting,
  onPerform,
  taskUpdate,
}: Readonly<{
  tab: CompanyTab;
  company: Company;
  view?: Company360View;
  // The composite read's own states, which the projects block needs to tell a
  // wait from a failure.
  loading: boolean;
  failed: boolean;
  openTaskId: string | null;
  onOpenTask: (activityId: string | null) => void;
  // Where a recommended step's citations lead. They use the page's own, so a
  // chip on the Tasks tab lands where the same chip on the overview does.
  onOpenRecord: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail: (activityId: string) => void;
  // The verbs the Tasks tab's finds perform: the meeting brief, the
  // composer, and a suggestion's own action.
  onPrepareMeeting: (activityId: string) => void;
  onDraftTo?: (contactId: string) => void;
  onPerform: (action: SuggestionAction) => void;
  taskUpdate: ReturnType<typeof useTaskUpdate>;
}>) {
  const t = useT();
  return (
    <>
      {tab === "deals" && !company.archived_at && (
        // The tab body's own stack: two bare sibling panels would read as one
        // card with a rule through it.
        <div className="co-tab-stack">
          {/* Beside the deals card, not inside it. The card's `extra` slot only
              renders when the deals section itself is readable. A reader with
              the contract grant and not the deal grant would then never see
              what the account is under contract for.
              In its own Panel: the block renders PanelBody rows, and bare over
              the deals card it reads as a line that fell out of one.
              The Panel is drawn only when the reader holds the contract grant
              (the same `contracts` slice the block reads) and the account has
              an agreement. A reader without the grant gets no empty card. An
              account with nothing on record gets none either, because the deals
              card under it already implies "no contract". */}
          {view?.state_strip?.contracts &&
            view.state_strip.contracts.active_count > 0 && (
              <Panel title={t("co.commercial.title")}>
                <CompanyContractState view={view} />
              </Panel>
            )}
          <CompanyDealsTab company={company} view={view} failed={failed} />
          {/* The deliveries this account is part of, as their own block under
              the pipeline. The tab reads "Deals & projects" because both are
              the account's work in flight. A reader who came for one finds the
              other without a second tab to try. */}
          <CompanyProjectsPanel
            companyId={company.id}
            view={view}
            loading={loading}
            failed={failed}
          />
        </div>
      )}
      {tab === "tasks" && !company.archived_at && (
        <CompanyTaskList
          company={company}
          view={view}
          failed={failed}
          onOpenTask={onOpenTask}
          update={taskUpdate}
          onPrepareMeeting={onPrepareMeeting}
          onOpenRecord={onOpenRecord}
          onOpenReceipt={onOpenReceipt}
          onOpenEmail={onOpenEmail}
          onPerform={onPerform}
        />
      )}
      {tab === "tasks" && !company.archived_at && (
        <HostedTask
          activityId={openTaskId}
          readOnly={false}
          onClose={() => onOpenTask(null)}
          update={taskUpdate}
        />
      )}
    </>
  );
}

// CompanyDealsTab: the pipeline plus the last commercial exchange, both cited
// evidence-or-omit off the composite read like every other business card.
// It holds the same loading/failed split CompanyBusinessGrid does. A card with
// no view says "could not load" or "not yet", and only the caller knows which.
//
// One Panel: the last offer reads the same open deals the pipeline list shows.
// So it renders in `DealsCard`'s `extra` slot, not as a second card repeating
// "this account's deals" under another heading.
function CompanyDealsTab({
  company,
  view,
  failed,
}: Readonly<{
  company: Company;
  view?: Company360View;
  failed: boolean;
}>) {
  if (!view && !failed) {
    return (
      <Card className="co-card">
        <Skeleton width="100%" height={96} />
      </Card>
    );
  }
  return (
    <DealsCard
      view={view}
      actions={
        <CompanyNewDealAction
          companyId={company.id}
          companyName={company.display_name}
        />
      }
      extra={<CompanyLastOffer view={view} />}
    />
  );
}

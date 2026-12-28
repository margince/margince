// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { ChannelPanel } from "../../components/channelpanel";
import type { useTaskUpdate } from "../../components/taskactions";
import type { CompanyTab } from "../../lib/companytab";
import { CompanyFocus } from "./companyfocus";
import { useCompanyVerbRefusal } from "./companyheader";
import { nextBarTask } from "./companynextbar";
import { CompanyOverviewCards } from "./companyoverviewcards";

type Company = components["schemas"]["Company"];
type Company360View = components["schemas"]["Company360"];

export type CompanyOverviewProps = Readonly<{
  company: Company;
  view?: Company360View;
  // The composite read's own pending flag (see CompanyRecordBody).
  loading: boolean;
  failed: boolean;
  onOpenRecord: (entityType: string, entityId: string) => void;
  onOpenEmail: (activityId: string) => void;
  onOpenTasks: () => void;
  // The brief of the meeting the card leads with.
  onPrepareMeeting?: (activityId: string) => void;
  // The step's own fallback verbs: a named task's detail modal, and the
  // header's Log-activity drawer.
  onOpenTask: (activityId: string) => void;
  onLogActivity: () => void;
  onDraftTo?: (contactId: string) => void;
  onOpenTab: (tab: CompanyTab) => void;
  // The tick on the Overview's task list, the same write the Tasks tab uses.
  taskUpdate?: ReturnType<typeof useTaskUpdate>;
}>;

// The Overview's body: the Focus card with what to do next and how the
// account stands, then the cards it is read from. Every part reads the 360 or
// the money summary, and the server refuses both for an archived account, so
// the page leaves it out.
export function CompanyReading({
  company,
  view,
  loading,
  failed,
  onOpenRecord,
  onOpenEmail,
  onOpenTasks,
  onPrepareMeeting,
  onOpenTask,
  onLogActivity,
  onDraftTo,
  onOpenTab,
  taskUpdate,
}: CompanyOverviewProps) {
  const ready = !loading && !failed ? view : undefined;
  const statement = useCompanyVerbRefusal(company);
  return (
    <>
      <CompanyFocus
        view={view}
        loading={loading}
        failed={failed}
        onOpenTab={onOpenTab}
        onOpenRecord={onOpenRecord}
        onOpenTask={onOpenTask}
        onOpenTasks={onOpenTasks}
        onPrepareMeeting={onPrepareMeeting}
        onDraftTo={onDraftTo}
        onLogActivity={onLogActivity}
        onOpenEmail={onOpenEmail}
        statement={statement}
      />
      <ChannelPanel
        recordType="company"
        recordId={company.id}
        canEdit={company.writable ?? false}
      />
      {ready && (
        <CompanyOverviewCards
          view={ready}
          shownTaskId={nextBarTask(ready)?.activity_id}
          taskUpdate={taskUpdate}
          onOpenTab={onOpenTab}
          onOpenTask={onOpenTask}
        />
      )}
    </>
  );
}

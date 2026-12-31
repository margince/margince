// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { OpenTaskRow } from "../../components/opentaskrow";
import type { useTaskUpdate } from "../../components/taskactions";
import { Button } from "../../design-system/atoms";
import { ListTodo, Users } from "../../design-system/icons";
import { OverviewCard, OverviewList } from "../../design-system/overviewcard";
import { RecordCardList } from "../../design-system/recordcard";
import { useT } from "../../i18n";
import { recordNamesIn } from "../../lib/company360";
import type { CompanyTab } from "../../lib/companytab";
import { useHiddenCoreFeatures } from "../../lib/corefeatures";
import { CompanyContactCard } from "./companycontactcard";
import {
  economicBuyerMissing,
  otherOpenTasks,
  strongestContacts,
} from "./companyoverviewrows";
import "../../components/company360.css";

type Company360 = components["schemas"]["Company360"];
type NextStep = NonNullable<Company360["next_steps"]>["data"][number];
type TaskUpdate = ReturnType<typeof useTaskUpdate>;
type Section = Company360["sections_omitted"][number];

/**
 * The cards under the Focus card, in two columns: the other open
 * tasks beside who is on file. What is in flight and the newest exchanges are
 * the card's own signals and evidence, so they have no card here. Each card's
 * link opens the tab that holds the whole list.
 */
export function CompanyOverviewCards({
  view,
  shownTaskId,
  taskUpdate,
  onOpenTab,
  onOpenTask,
}: Readonly<{
  view: Company360;
  // The task the Focus card's step already names, left out of the list.
  shownTaskId?: string;
  // The tick's write. Absent draws no tick: a box that cannot be ticked is
  // worse than none.
  taskUpdate?: TaskUpdate;
  onOpenTab: (tab: CompanyTab) => void;
  onOpenTask: (activityId: string) => void;
}>) {
  return (
    // Two cells of one grid, so the contacts take the whole row when no
    // other task is open.
    <div className="co-overview-grid">
      <OtherOpenTasks
        view={view}
        shownTaskId={shownTaskId}
        taskUpdate={taskUpdate}
        onOpenTab={onOpenTab}
        onOpenTask={onOpenTask}
      />
      <ContactsCard view={view} onOpenTab={onOpenTab} />
    </div>
  );
}

// A section this reader may not see says so instead of reading as empty.
function emptyWords(
  view: Company360,
  sections: readonly Section[],
): "co.section.restricted" | undefined {
  return sections.every((section) => view.sections_omitted.includes(section))
    ? "co.section.restricted"
    : undefined;
}

function OtherOpenTasks({
  view,
  shownTaskId,
  taskUpdate,
  onOpenTab,
  onOpenTask,
}: Readonly<{
  view: Company360;
  shownTaskId?: string;
  taskUpdate?: TaskUpdate;
  onOpenTab: (tab: CompanyTab) => void;
  onOpenTask: (activityId: string) => void;
}>) {
  const t = useT();
  const steps = otherOpenTasks(view, shownTaskId);
  const restricted = emptyWords(view, ["next_steps"]);
  // Nothing left to list draws no card; the header keeps Add task.
  if (steps.length === 0 && !restricted) {
    return null;
  }
  return (
    <OverviewCard
      title={t("co.overview.otherOpen")}
      action={
        <Button variant="link" onClick={() => onOpenTab("tasks")}>
          {t("record.allTasks")}
        </Button>
      }
      glyph={ListTodo}
      empty={restricted && t(restricted)}
    >
      {steps.length > 0 && (
        <OverviewList>
          {steps.map((step) => (
            <TaskRow
              key={step.activity_id}
              step={step}
              view={view}
              taskUpdate={taskUpdate}
              onOpenTask={onOpenTask}
            />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

function TaskRow({
  step,
  view,
  taskUpdate,
  onOpenTask,
}: Readonly<{
  step: NextStep;
  view: Company360;
  taskUpdate?: TaskUpdate;
  onOpenTask: (activityId: string) => void;
}>) {
  const nameOf = recordNamesIn(view);
  const linked =
    (step.linked_deal_id && nameOf("deal", step.linked_deal_id)) ||
    (step.linked_contact_id && nameOf("contact", step.linked_contact_id)) ||
    undefined;
  return (
    <OpenTaskRow
      // The company read carries no per-row `writable`, so every row keeps
      // its tick.
      task={{ ...step, id: step.activity_id, writable: true }}
      asOf={view.as_of}
      taskUpdate={taskUpdate}
      forName={linked}
      title={
        <button
          type="button"
          className="co-rowlink"
          onClick={() => onOpenTask(step.activity_id)}
        >
          {step.subject}
        </button>
      }
    />
  );
}

function ContactsCard({
  view,
  onOpenTab,
}: Readonly<{ view: Company360; onOpenTab: (tab: CompanyTab) => void }>) {
  const t = useT();
  const disabled = useHiddenCoreFeatures();
  const contacts = strongestContacts(view);
  if (disabled.includes("contacts")) {
    return null;
  }
  return (
    <OverviewCard
      title={t("tab.contacts")}
      action={
        <Button variant="link" onClick={() => onOpenTab("contacts")}>
          {t("co.overview.allContacts")}
        </Button>
      }
      glyph={Users}
      empty={t(emptyWords(view, ["contacts"]) ?? "co.rail.contacts.empty")}
      foot={
        economicBuyerMissing(view)
          ? t("co.overview.noEconomicBuyer")
          : undefined
      }
      footTone="warn"
    >
      {contacts.length > 0 && (
        <RecordCardList>
          {contacts.map((contact) => (
            <li key={contact.contact_id}>
              <CompanyContactCard
                contact={contact}
                companyName={view.company.display_name}
              />
            </li>
          ))}
        </RecordCardList>
      )}
    </OverviewCard>
  );
}

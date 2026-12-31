// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { OpenTaskRow, openTaskOf } from "../../components/opentaskrow";
import { useTaskUpdate } from "../../components/taskactions";
import { Button } from "../../design-system/atoms";
import { ListTodo } from "../../design-system/icons";
import { OverviewCard, OverviewList } from "../../design-system/overviewcard";
import { useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { omitted } from "../../lib/contact360";
import { worklistKey } from "../../lib/workkeys";
import { owedTasks } from "./contactpromises";
import { nextBarChoice } from "./contacttoday";

// The contact's open reminders under the Next bar, soonest due first as the
// 360 sends them, each with its Done tick. A task a user filed is a
// commitment, and the Commitments card lists it. The task the bar draws is
// not listed again, and with nothing left the card is not drawn.

type Contact360 = components["schemas"]["Contact360"];

export function ContactOpenTasks({
  view,
  onAllTasks,
}: Readonly<{
  view: Contact360;
  onAllTasks: () => void;
}>) {
  const t = useT();
  const companyZone = useCompanyZone();
  const contactId = view.contact.id;
  const taskUpdate = useTaskUpdate([["contact360", contactId], worklistKey]);
  const withheld = omitted(view, "next_steps");
  const owed = new Set(owedTasks(view).map((task) => task.id));
  const rows = withheld
    ? []
    : nextBarChoice(view.moment, view).rest.filter(
        (task) => !owed.has(task.id),
      );
  // Nothing left to list draws no card; Add task stays in the header and
  // the Next panel.
  if (!withheld && rows.length === 0) {
    return null;
  }
  return (
    <OverviewCard
      title={t("contact.card.openTasks")}
      action={
        <Button variant="link" onClick={onAllTasks}>
          {t("record.allTasks")}
        </Button>
      }
      glyph={ListTodo}
      empty={withheld ? t("state.withheld") : undefined}
    >
      {rows.length > 0 && (
        <OverviewList>
          {rows.map((task) => (
            <OpenTaskRow
              key={task.id}
              task={openTaskOf(
                task,
                view.as_of,
                t("task.untitled"),
                companyZone,
              )}
              asOf={view.as_of}
              taskUpdate={taskUpdate}
            />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

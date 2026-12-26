// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { dealConversation } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/button";
import { ArrowRight } from "../../design-system/icons";
import { useT } from "../../i18n";
import { actionText, dealHref, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { openQueue } from "./brief.queue";
import { conciseDealName } from "./daily.pipeline";
import { checkLabel } from "./home.check";

/**
 * What the row's link does. A deal the reader works on opens in the Worklist,
 * on its task when the step is one; any other deal opens its record.
 */
function rowGo(row: HomeDealRow, check: boolean) {
  if (check) return { press: () => openQueue(`deal:${row.id}`, "deals") };
  const task = row.action?.kind === "open_task" ? row.action.task_id : null;
  const opens =
    readersOwn(row) &&
    (row.counts_for_today || !row.action || row.action.kind === "create_task");
  return opens
    ? {
        press: () =>
          task
            ? openQueue(`task:${task}`)
            : openQueue(`deal:${row.id}`, "deals"),
      }
    : { href: dealHref(row) };
}

export function DealName({
  row,
  check,
}: Readonly<{ row: HomeDealRow; check: boolean }>) {
  const go = rowGo(row, check);
  const name = conciseDealName(row.name, row.company?.name);
  if (go.href) return <AppLink href={go.href}>{name}</AppLink>;
  return (
    <Button
      variant="link"
      align="start"
      className="btn-valuelabel"
      onClick={go.press}
    >
      {name}
    </Button>
  );
}

export function DealGo({
  row,
  check,
}: Readonly<{ row: HomeDealRow; check: boolean }>) {
  const t = useT();
  const go = rowGo(row, check);
  const conversation =
    !check && dealConversation(row, (id) => openQueue(`task:${id}`));
  if (conversation) return conversation;
  const verb = check
    ? checkLabel(row, t)
    : (actionText(row, t) ?? t("daily.deals.preview"));
  if (go.href) {
    return (
      <AppLink className="daily-arrow-link" href={go.href}>
        {verb}
        <ArrowRight aria-hidden="true" />
      </AppLink>
    );
  }
  return (
    <button
      type="button"
      className="link-button daily-arrow-link"
      aria-label={t("home.row.verbFor", {
        verb,
        title: conciseDealName(row.name, row.company?.name),
      })}
      onClick={go.press}
    >
      {verb}
      <ArrowRight aria-hidden="true" />
    </button>
  );
}

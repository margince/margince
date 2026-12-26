// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { dealConversation } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/button";
import { ArrowRight } from "../../design-system/icons";
import { useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import { actionText, dealHref, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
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

type DealActionProps = Readonly<{
  row: HomeDealRow;
  check: boolean;
  taskId?: string;
}>;
export function DealGo(props: DealActionProps) {
  return (
    <>
      {props.taskId && !props.check && <DealAction {...props} />}
      <DealAction
        row={props.row}
        check={props.check}
        request={!!props.taskId}
      />
    </>
  );
}
function DealAction({
  request,
  row,
  check,
  taskId,
}: DealActionProps & { request?: boolean }) {
  const t = useT();
  const task = !check && taskId;
  const go = task
    ? { press: () => openQueue(`task:${task}`) }
    : rowGo(row, check);
  const conversation =
    !request &&
    !task &&
    !check &&
    dealConversation(row, (id) => openQueue(`task:${id}`));
  if (conversation) return conversation;
  const verb = task
    ? t("home.action.openTask")
    : request && !check
      ? t("daily.deals.openRequest")
      : check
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

export function DealCompany({ row }: Readonly<{ row: HomeDealRow }>) {
  const company = row.company;
  const route = company ? recordRoute("company", company.id) : null;
  if (!company || !route) return null;
  return (
    <AppLink className="daily-deal-company" href={routeHash(route)}>
      {company.name}
    </AppLink>
  );
}

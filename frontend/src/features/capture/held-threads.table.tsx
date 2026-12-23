// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import { Button, Checkbox } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { DataTable } from "../../design-system/datatable";
import { IconAction } from "../../design-system/iconaction";
import {
  PageSelectBox,
  SelectAllControls,
  useClearOnEscape,
  useRowSelection,
  useSelectAll,
} from "../../design-system/listselection";
import { SelectionBar } from "../../design-system/selectionbar";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { THREAD_BATCH_LIMIT } from "../../lib/audienceservice";
import type { HeldDecide } from "./held-threads.decide";
import { StandInCaption } from "./held-threads.standin";
import "./held-threads.css";

import type { HeldThread } from "./held-threads";
import {
  ArrivedAt,
  ThreadParticipants,
  ThreadSubject,
  WhyCell,
} from "./held-threads.cells";

// The held list with a box on every row. A backlog is shared or kept a page at
// a time instead of one drawer per thread.
const rowKey = (row: HeldThread) => row.thread_key;

export function HeldThreadTable({
  rows,
  decide,
  failed,
  stale,
  onLoadMore,
  onOpenMail,
}: Readonly<{
  rows: HeldThread[];
  decide: HeldDecide;
  failed: boolean;
  /** The rows belong to the previous search, so no answer may act on them. */
  stale: boolean;
  onLoadMore?: () => void;
  onOpenMail: (activityId: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const picked = useRowSelection({
    rows,
    keyOf: rowKey,
    limit: THREAD_BATCH_LIMIT,
  });
  const selection = {
    selected: picked.selected,
    onChange: picked.onChange,
    limit: picked.limit,
    label: (row: HeldThread) =>
      t("bulk.selectRow", { name: row.subject ?? "" }),
    bar: null,
  };
  const all = useSelectAll({
    rows,
    pageRows: rows,
    rowKey,
    selection,
    hasMore: onLoadMore !== undefined,
    onLoadMore,
    failed,
  });
  const ticked = picked.selected.size > 0;
  const bar = useRef<HTMLDivElement>(null);
  useClearOnEscape(bar, picked.clear, '[role="dialog"]');
  useEffect(() => {
    if (!ticked) return;
    const pageBox = bar.current?.querySelector("input");
    return () => {
      if (document.activeElement === document.body) pageBox?.focus();
    };
  }, [ticked]);
  const decideSelected = (share: boolean) => {
    void decide.run(picked.selectedRows, share);
    picked.clear();
  };
  return (
    <>
      {/* The bar stays with nothing ticked, and Escape then belongs to the drawer. */}
      <SelectionBar barRef={ticked ? bar : undefined}>
        <PageSelectBox all={all} />
        {ticked && (
          <>
            <span>
              {plural("bulk.selected", picked.selected.size, {
                count: formatNumber(picked.selected.size, locale),
              })}
            </span>
            <Button
              disabled={stale || decide.running === false}
              pending={decide.running === true}
              onClick={() => decideSelected(true)}
            >
              {t("heldThreads.share")}
            </Button>
            <Button
              disabled={stale || decide.running === true}
              pending={decide.running === false}
              onClick={() => decideSelected(false)}
            >
              {t("heldThreads.keep")}
            </Button>
          </>
        )}
        <SelectAllControls all={all} />
      </SelectionBar>
      <DataTable
        fold
        label={t("heldThreads.title")}
        rows={rows}
        rowKey={rowKey}
        columns={[
          {
            key: "subject",
            header: t("heldThreads.colThread"),
            grow: true,
            render: (row) => (
              <div className="held-threads-row">
                <Checkbox
                  className="lt-select"
                  label={selection.label(row)}
                  labelHidden
                  checked={selection.selected.has(rowKey(row))}
                  onChange={() =>
                    selection.onChange(
                      [row],
                      !selection.selected.has(rowKey(row)),
                    )
                  }
                />
                <CellStack>
                  <ThreadSubject row={row} onOpen={onOpenMail} />
                  <ThreadParticipants row={row} beside />
                  <StandInCaption row={row} />
                </CellStack>
              </div>
            ),
          },
          {
            key: "why",
            header: t("heldThreads.colWhy"),
            render: (row) => <WhyCell row={row} />,
          },
          {
            key: "when",
            header: t("heldThreads.colWhen"),
            render: (row) => <ArrivedAt row={row} />,
          },
          {
            key: "actions",
            header: t("table.actions"),
            headerHidden: true,
            fold: "end",
            render: (row) => (
              <RowDecision row={row} decide={decide} stale={stale} />
            ),
          },
        ]}
      />
    </>
  );
}

// The two answers a held thread takes, on its own row.
function RowDecision({
  row,
  decide,
  stale,
}: Readonly<{ row: HeldThread; decide: HeldDecide; stale: boolean }>) {
  const t = useT();
  const locked = stale || decide.running !== null;
  return (
    <span className="held-threads-decision">
      <IconAction
        action="share"
        label={t("heldThreads.share")}
        disabled={locked}
        onClick={() => void decide.run([row], true)}
      />
      <IconAction
        action="hide"
        label={t("heldThreads.keep")}
        disabled={locked}
        onClick={() => void decide.run([row], false)}
      />
    </span>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { Button } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { DataTable } from "../../design-system/datatable";
import { IconAction } from "../../design-system/iconaction";
import type { ListSelection } from "../../design-system/listcolumn";
import { RowSelect } from "../../design-system/listgrid";
import {
  PageSelectBox,
  SelectAllControls,
  useRowSelection,
  useSelectAll,
} from "../../design-system/listselection";
import { SelectionBar } from "../../design-system/selectionbar";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { THREAD_BATCH_LIMIT } from "../../lib/audienceservice";
import { useOpenEmail } from "../../lib/openemail";
import { useViewerZone } from "../../lib/viewerzone";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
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
  onLoadMore,
}: Readonly<{
  rows: HeldThread[];
  decide: HeldDecide;
  failed: boolean;
  onLoadMore?: () => void;
}>) {
  const zone = useViewerZone();
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [openEmail, setOpenEmail] = useOpenEmail();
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
  const decideSelected = (share: boolean) => {
    decide.run(picked.selectedRows, share);
    picked.clear();
  };
  return (
    <>
      <SelectionBar>
        <PageSelectBox all={all} />
        {picked.selected.size > 0 && (
          <>
            <span>
              {plural("bulk.selected", picked.selected.size, {
                count: formatNumber(picked.selected.size, locale),
              })}
            </span>
            <Button
              pending={decide.running === true}
              onClick={() => decideSelected(true)}
            >
              {t("heldThreads.share")}
            </Button>
            <Button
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
                <HeldRowSelect row={row} selection={selection} />
                <CellStack>
                  <ThreadSubject row={row} onOpen={setOpenEmail} />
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
            render: (row) => <RowDecision row={row} decide={decide} />,
          },
        ]}
      />
      <OpenEmailDrawer
        activityId={openEmail}
        zone={zone}
        onClose={() => setOpenEmail(null)}
      />
    </>
  );
}

// The two answers a held thread takes, on its own row.
function RowDecision({
  row,
  decide,
}: Readonly<{ row: HeldThread; decide: HeldDecide }>) {
  const t = useT();
  return (
    <span className="held-threads-decision">
      <IconAction
        action="share"
        label={t("heldThreads.share")}
        disabled={decide.running !== null}
        onClick={() => decide.run([row], true)}
      />
      <IconAction
        action="hide"
        label={t("heldThreads.keep")}
        disabled={decide.running !== null}
        onClick={() => decide.run([row], false)}
      />
    </span>
  );
}

// Every held row can be ticked, so the refusal place never shows a reason; it
// still needs its own id, as the list's identity cell gives each row one.
function HeldRowSelect({
  row,
  selection,
}: Readonly<{ row: HeldThread; selection: ListSelection<HeldThread> }>) {
  const reasonId = useId();
  return (
    <RowSelect
      row={row}
      rowKey={rowKey}
      selection={selection}
      refusal={{ reasonId }}
    />
  );
}

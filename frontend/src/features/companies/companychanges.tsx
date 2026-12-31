// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useId, useRef, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { ExpanderChevron } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { IconAction } from "../../design-system/iconaction";
import { OffsiteLink } from "../../design-system/offsitelink";
import { takesPress } from "../../design-system/pressable";
import { LoadMoreButton } from "../../design-system/querystates";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { WorkGroup, WorkRow, type WorkTime } from "../../design-system/workrow";
import {
  formatDateAbbrev,
  formatDayMonthNearYear,
  formatNumber,
} from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { webUrl } from "../../format/weburl";
import { useLocale, usePlural, useT } from "../../i18n";
import { accessRefused } from "../../lib/problem";
import { signalKindLabel } from "../../lib/recordlabels";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import type { Company } from "./companies";
import {
  type Change,
  changeRows,
  type Signal,
  type TechnologyChanges,
  tallyTechnology,
} from "./companychanges.fold";
import { changeMark, TECHNOLOGY_MARK } from "./companychanges.mark";
import {
  type ChangeVerbs,
  useChangeVerbs,
  useCompanyChanges,
} from "./companychanges.queries";
import { CompanyTaskSkeleton } from "./companytask.skeleton";
import "./companychanges.css";

/** What changed at the company: each change can become a task or be dismissed for the team. */
export function CompanyChanges({
  company,
  onOpenTask,
}: Readonly<{
  company: Pick<Company, "id" | "writable">;
  onOpenTask: (taskId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const query = useCompanyChanges(company.id);
  const verbs = useChangeVerbs(company, onOpenTask);
  const section = useRef<HTMLDivElement>(null);
  const rows = changeRows(query.data?.pages.flatMap((page) => page.data) ?? []);
  const state = stateOf(query, rows.length);
  const count = formatNumber(rows.length, locale);
  return (
    <div className="co-changes" ref={section} tabIndex={-1}>
      <WorkGroup
        heading={t("co.changes.title")}
        headingSize="xsmall"
        count={
          state === "ready" ? `${count}${query.hasNextPage ? "+" : ""}` : ""
        }
      >
        {state === "ready" ? (
          rows.map((row, at) =>
            "technology" in row ? (
              <TechnologyRow
                key={TECHNOLOGY}
                changes={row.technology}
                verbs={verbs}
                place={{ section, at }}
              />
            ) : (
              <ChangeRow
                key={row.signal.id}
                change={row}
                verbs={verbs}
                place={{ section, at }}
              />
            ),
          )
        ) : (
          <div className="co-changes-state" data-state={state}>
            {state === "loading" ? (
              <CompanyTaskSkeleton />
            ) : (
              <SurfaceState
                state={state}
                loadingLabel={t("co.changes.title")}
                emptyLabel={t("co.changes.empty")}
                detail={{ onRetry: () => void query.refetch() }}
              >
                {null}
              </SurfaceState>
            )}
          </div>
        )}
      </WorkGroup>
      {state === "ready" && query.isError && <ErrorLine error={query.error} />}
      <LoadMoreButton query={query} label={t("worklist.handled.showMore")} />
    </div>
  );
}

// A failed refresh keeps the rows, but a refusal of access takes them back.
function stateOf(
  query: ReturnType<typeof useCompanyChanges>,
  rows: number,
): SectionState {
  if (query.isError && accessRefused(query.error)) return "withheld";
  if (query.isPending) return "loading";
  if (rows > 0) return "ready";
  return query.isError ? "failed" : "empty";
}

/** Where a row stands, for the focus its removal drops. */
type Place = Readonly<{
  section: RefObject<HTMLDivElement | null>;
  at: number;
  /** For a change in the technology row: the keys of the row that stays. */
  within?: readonly string[];
}>;

const TECHNOLOGY = "technology";

type RowProps = Readonly<{ verbs: ChangeVerbs; place: Place }>;

function ChangeRow({
  change,
  verbs,
  place,
}: RowProps & Readonly<{ change: Change }>) {
  const t = useT();
  const { signal } = change;
  return (
    <WorkRow
      rowKey={signal.id}
      mark={changeMark(signal, t)}
      title={signal.summary}
      detail={<ChangeDetail signal={signal} />}
      time={useDayOf(signal)}
      glyphActions
      actions={<ChangeActions change={change} verbs={verbs} place={place} />}
    />
  );
}

function ChangeActions({
  change,
  verbs,
  place,
}: RowProps & Readonly<{ change: Change }>) {
  const t = useT();
  const { signal, signals } = change;
  const { addAsTask, dismiss } = verbs;
  const actions = useRowHandoff(place);
  const [adds, setAdds] = useState(false);
  const busy = verbs.isAdding(change) || verbs.isMarking(signals);
  if (!addAsTask && !dismiss) return null;
  return (
    // ds:ignore display: contents, the row spaces the verbs
    <span className="co-changes-verbs" ref={actions}>
      {addAsTask && (
        <IconAction
          variant="bare"
          action="create"
          label={t("tasks.addAsNamed", { title: signal.summary })}
          reason={verbs.isAdded(change) && !busy ? t("tasks.added") : undefined}
          // The verb that was pressed waits to the end: `disabled` would drop its focus.
          pending={busy && adds}
          disabled={busy && !adds}
          onClick={() => {
            setAdds(true);
            addAsTask(change);
          }}
        />
      )}
      {dismiss && (
        <IconAction
          variant="bare"
          action="dismiss"
          label={t("co.changes.dismissNamed", { summary: signal.summary })}
          pending={busy && !adds}
          disabled={busy && adds}
          onClick={() => {
            setAdds(false);
            dismiss(signals);
          }}
        />
      )}
    </span>
  );
}

function TechnologyRow({
  changes,
  verbs,
  place,
}: RowProps & Readonly<{ changes: TechnologyChanges["technology"] }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const region = useId();
  const actions = useRowHandoff(place);
  const { title, detail } = useTechnologyWords(changes);
  const signals = changes.flatMap((change) => change.signals);
  const within = [TECHNOLOGY, ...changes.map(({ signal }) => signal.id)];
  const { dismiss } = verbs;
  return (
    <WorkRow
      rowKey={TECHNOLOGY}
      mark={TECHNOLOGY_MARK}
      title={title}
      detail={detail}
      time={useDayOf(changes[0].signal)}
      glyphActions
      actions={
        // ds:ignore display: contents, the row spaces the verbs
        <span className="co-changes-verbs" ref={actions}>
          <IconAction
            variant="bare"
            icon={<ExpanderChevron />}
            label={t(open ? "co.changes.tech.hide" : "co.changes.tech.show")}
            disclosure={{ expanded: open, controls: region }}
            onClick={() => setOpen(!open)}
          />
          {dismiss && (
            <IconAction
              variant="bare"
              action="dismiss"
              label={t("co.changes.dismissNamed", { summary: title })}
              pending={verbs.isMarking(signals)}
              onClick={() => dismiss(signals)}
            />
          )}
        </span>
      }
    >
      {open && (
        <div id={region}>
          <WorkGroup open>
            {changes.map((change) => (
              <TechnologyChange
                key={change.signal.id}
                change={change}
                verbs={verbs}
                place={{ ...place, within }}
              />
            ))}
          </WorkGroup>
        </div>
      )}
    </WorkRow>
  );
}

function TechnologyChange({
  change,
  verbs,
  place,
}: RowProps & Readonly<{ change: Change }>) {
  return (
    <WorkRow
      mark={null}
      title={change.signal.summary}
      time={useDayOf(change.signal)}
      glyphActions
      actions={<ChangeActions change={change} verbs={verbs} place={place} />}
    />
  );
}

/** "3 gone, 1 new", and the names under it. */
function useTechnologyWords(changes: TechnologyChanges["technology"]) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const list = listFormat(locale, { type: "unit" });
  const { gone, new: added, changed } = tallyTechnology(changes);
  const counted = (count: number) => ({ count: formatNumber(count, locale) });
  const counts = [
    gone.count > 0 &&
      plural("co.changes.tech.gone", gone.count, counted(gone.count)),
    added.count > 0 &&
      plural("co.changes.tech.new", added.count, counted(added.count)),
    changed.count > 0 &&
      plural("co.changes.tech.changed", changed.count, counted(changed.count)),
  ].filter((part) => part !== false);
  const names = [
    gone.names.length > 0 &&
      t("co.changes.tech.goneNames", { names: list.format(gone.names) }),
    added.names.length > 0 &&
      t("co.changes.tech.newNames", { names: list.format(added.names) }),
    changed.names.length > 0 &&
      t("co.changes.tech.changedNames", { names: list.format(changed.names) }),
  ].filter((part) => part !== false);
  return {
    title: t("co.changes.tech.title", { parts: list.format(counts) }),
    detail: names.join(" · ") || signalKindLabel("technical_change", t),
  };
}

function useDayOf({ detected_at }: Signal): WorkTime {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = new Date(useNow(0));
  return {
    text: formatDayMonthNearYear(detected_at, locale, zone, now),
    spoken: formatDateAbbrev(detected_at, locale, zone),
  };
}

function ChangeDetail({ signal }: Readonly<{ signal: Signal }>) {
  const t = useT();
  const page = citedPage(signal);
  return (
    <span className="co-changes-detail">
      <span>{signalKindLabel(signal.kind, t)}</span>
      {signal.entity_type === "project" && signal.entity_id && (
        <AppLink
          className="link-button"
          href={routeHash({ screen: "projects", id: signal.entity_id })}
        >
          {t("co.signals.openProject")}
        </AppLink>
      )}
      {page && (
        <OffsiteLink href={page}>{t("co.signals.openSource")}</OffsiteLink>
      )}
    </span>
  );
}

/** The first page the signal cites that a browser can open. */
function citedPage({ evidence }: Signal): string | undefined {
  // The client validates no response body, and a newer server may send another shape.
  const cited = Array.isArray(evidence) ? evidence : [];
  return (
    cited.find(
      (one) =>
        one?.source_type === "page" &&
        typeof one.source_id === "string" &&
        webUrl(one.source_id) !== null,
    )?.source_id ?? undefined
  );
}

// A row that leaves takes the focused verb with it. The next row takes the
// focus, or the row that holds a nested one, or the section where none is left.
function useRowHandoff({ section, at, within }: Place) {
  const verbs = useRef<HTMLSpanElement>(null);
  const landing = () => {
    const rows = [...(section.current?.querySelectorAll("[data-key]") ?? [])];
    const row = within
      ? rows.find((each) =>
          within.includes(each.getAttribute("data-key") ?? ""),
        )
      : (rows[at + 1] ?? rows[at - 1]);
    const verb = [
      ...(row?.querySelectorAll<HTMLElement>(
        ":scope > .work-row-actions button",
      ) ?? []),
    ].find(takesPress);
    return verb ?? section.current;
  };
  // The last change but one takes the technology row with it, and the commit draws
  // the change that stays as a row of its own.
  useFocusHandoff(verbs, landing, { afterCommit: within !== undefined });
  return verbs;
}

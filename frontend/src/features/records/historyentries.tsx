import {
  type InfiniteData,
  type UseInfiniteQueryResult,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, Card, EmptyState } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { LoadMoreButton, QueryStates } from "../../design-system/querystates";
import { ProvenanceTag } from "../../design-system/trust";
import { formatDateTime, formatNumber } from "../../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { EntityKind } from "../../lib/entity";
import { historyFieldLabel } from "../../lib/historyfieldlabels";
import { historyLine } from "../../lib/historyline";
import { undoRefusalKey, VERSION_SKEW_CODE } from "../../lib/historyundo";
import { type HistoryValueCtx, historyValue } from "../../lib/historyvalues";
import { problemCodeOf, problemMessageOf, unwrap } from "../../lib/problem";
import { useRecordRestore } from "../../lib/recordrestore";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import {
  type EntryFieldChange,
  entryFieldChanges,
  provenanceOfEntry,
} from "./history.logic";
import { HistoryEdgeDetail } from "./historyedge";
import { HistoryFieldDiff } from "./historyfielddiff";
import { LeftBehindNotice, useLeftBehind } from "./historyleftbehind";
import { isMergeReference, MergedRecordName } from "./historymergedref";
import { historyRows } from "./historyreversal";
import { actorName, ReversalPairRow } from "./historyreversalrow";
import "./history.css";

// The per-record change list: one sentence per audit_log row, from its verb
// and actor, never from its before/after diffs. A link change keeps the
// server's English sentence (historyline.ts).

type AuditHistoryEntry = components["schemas"]["AuditHistoryEntry"];
type AuditHistoryListResponse =
  components["schemas"]["AuditHistoryListResponse"];

export function useRecordHistory(
  kind: EntityKind,
  id: string,
  // Whether to fetch at all. A caller that reads the history to describe ONE
  // recorded event — the lead page naming what its promotion did — has nothing
  // to read on a record where that event never happened, and a disabled query
  // says so rather than paying for a page nothing renders. Defaults to on, so
  // the History tab is unchanged.
  enabled = true,
  // One verb, for a caller describing a single recorded event. Without it that
  // caller pages the whole trail looking for its row — and one that read only
  // the first page got a confident wrong answer on exactly the records somebody
  // worked hardest, because those are the ones with enough other rows to push
  // it off. Absent means the whole history, which is what the History tab wants.
  action?: string,
): UseInfiniteQueryResult<InfiniteData<AuditHistoryListResponse>> {
  return useInfiniteQuery({
    // The verb is part of the key: a filtered read and the whole trail are
    // different answers, and sharing a cache entry would serve one for the
    // other depending on which mounted first.
    queryKey: ["record-history", kind, id, action ?? null],
    enabled,
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) => {
      return unwrap(
        await api.GET("/records/{entity_type}/{id}/history", {
          params: {
            path: { entity_type: kind, id },
            query: {
              limit: 20,
              ...(pageParam ? { cursor: pageParam } : {}),
              ...(action ? { action } : {}),
            },
          },
        }),
      );
    },
    getNextPageParam: (last) => last?.page?.next_cursor ?? null,
  });
}

// What one entry CHANGED, under the sentence saying that it did.
//
// It sits on this list rather than only in the per-field panel because this is
// the list a reader opens first, and a change nobody can see is a change
// nobody can check.
function EntryFieldDetail({
  changes,
  currency,
  kind,
}: Readonly<{
  changes: readonly EntryFieldChange[];
  currency: string | null | undefined;
  kind: EntityKind;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  if (changes.length === 0) {
    return null;
  }
  const valueCtx: HistoryValueCtx = { currency, locale, zone: readerZone };
  return (
    <ul className="entry-fields">
      {changes.map((change) => (
        <li key={change.field} className="entry-field">
          <span>{historyFieldLabel(change.field, t)}</span>
          {isMergeReference(change.field) && change.newValue ? (
            <MergedRecordName kind={kind} id={change.newValue} />
          ) : (
            <HistoryFieldDiff
              field={change.field}
              oldValue={change.oldValue}
              newValue={change.newValue}
              oldPrecision={change.oldPrecision}
              newPrecision={change.newPrecision}
              values={valueCtx}
            />
          )}
        </li>
      ))}
    </ul>
  );
}

// What a change put back needs from the record it belongs to.
export type RecordRestore = Readonly<{
  // The last-seen version, which the restore pins with If-Match. Undefined is
  // a caller holding no claim about what it would overwrite, and the button is
  // not offered: last-write-wins is not something this control may choose.
  version: number | undefined;
  // Re-read the record. The history's own queries are this panel's to
  // invalidate; the record the change belongs to is the caller's, and the two
  // must arrive together or the new `restore` entry describes a record on
  // screen that does not yet show it.
  onRestored: () => void;
  // Set by the history panel itself, never by a caller: the notice about what
  // an archive's restore left behind belongs to the panel, because the refetch
  // after the press regroups the entry and unmounts the button that pressed.
  onLeftBehind?: (count: number) => void;
}>;

// A refusal in the reader's own words.
//
// The SAME words in both places: shown up front under a button nobody may
// press, and after a press the server refused with the same code. A refusal
// found at press time and one shown in advance must not read as two different
// products, so there is one sentence per reason and both readers ask for it
// here.
function refusalSentence(
  reason: string | null | undefined,
  detail: string | null | undefined,
  t: (key: MessageKey) => string,
): string | undefined {
  const key = undoRefusalKey(reason);
  if (key) {
    return t(key);
  }
  // A server naming a reason this build predates. Its own detail is the only
  // honest wording left — inventing one here would describe a case nobody has
  // written down.
  return detail ?? undefined;
}

// What undoing an entry of each of these verbs does to the record, said before
// the press lands. The verbs are the audit trail's own.
const INVERSE_CONFIRM: Readonly<Record<string, MessageKey | undefined>> = {
  create: "history.undo.confirmCreateBody",
  archive: "history.undo.confirmArchiveBody",
  promote: "history.undo.confirmPromoteBody",
};

// The words of one press. Putting a change back and putting a REVERSAL back
// are one write with two intents. The second redoes what the first undid, so
// the two must never read the same on adjacent rows.
const PRESS_WORDS = {
  undo: {
    label: "history.undo.action",
    title: "history.undo.confirmTitle",
    body: "history.undo.confirmBody",
  },
  redo: {
    label: "history.undo.redo",
    title: "history.undo.redoConfirmTitle",
    body: "history.undo.redoConfirmBody",
  },
} as const satisfies Record<
  string,
  { label: MessageKey; title: MessageKey; body: PluralBase }
>;

type PressIntent = keyof typeof PRESS_WORDS;

function UndoButton({
  entry,
  kind,
  id,
  changes,
  currency,
  restore,
  intent = "undo",
}: Readonly<{
  entry: AuditHistoryEntry;
  kind: EntityKind;
  id: string;
  changes: readonly EntryFieldChange[];
  currency: string | null | undefined;
  restore: RecordRestore;
  intent?: PressIntent;
}>) {
  const words = PRESS_WORDS[intent];
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const client = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  // What the server said when it refused the press. Held apart from the
  // advisory answer below because the two can differ: the read cannot hold a
  // lock, so a change that looked restorable a moment ago may not be one now.
  const [refused, setRefused] = useState<string | null>(null);

  const putBack = useRecordRestore({
    onSuccess: (done) => {
      setRefused(null);
      restore.onLeftBehind?.(done.left_behind?.length ?? 0);
      setConfirming(false);
      client.invalidateQueries({ queryKey: ["record-history", kind, id] });
      client.invalidateQueries({ queryKey: ["field-history", kind, id] });
      restore.onRestored();
    },
    onError: (error) => {
      restore.onLeftBehind?.(0);
      const code = problemCodeOf(error);
      if (code === VERSION_SKEW_CODE) {
        // The record moved rather than the change being unrestorable. Re-read
        // both, so the reader decides against what the record says NOW.
        client.invalidateQueries({ queryKey: ["record-history", kind, id] });
        client.invalidateQueries({ queryKey: ["field-history", kind, id] });
        restore.onRestored();
        setRefused(t("history.undo.versionSkew"));
        setConfirming(false);
        return;
      }
      setRefused(refusalSentence(code, null, t) ?? problemMessageOf(error, t));
      setConfirming(false);
    },
  });

  const advisory = entry.undoable;
  const version = restore.version;
  // Nothing to offer: an installation whose read does not answer the question,
  // or a caller with no version to pin the write against.
  if (!advisory || version === undefined) {
    return null;
  }

  // An undo that archives, un-archives or demotes says so first: it moves the
  // whole record rather than a field.
  // A link's own entries keep the link's wording.
  const verbBody = entry.edge ? undefined : INVERSE_CONFIRM[entry.action];
  const upFront = advisory.undoable
    ? undefined
    : (refusalSentence(advisory.reason, advisory.detail, t) ??
      t("common.errorNoCause"));
  const press = () => {
    // Two presses get confirmed, for the same reason: the reader is told what
    // the write will do before it lands on somebody else's data.
    //
    // More than one field moves — they are told which, and what each goes back
    // to. And ANY link change, because reversing one removes or re-points a
    // connection between two records rather than editing a value on this one.
    // An edge entry carries no field changes at all, so the field count alone
    // would wave through the more consequential of the two.
    if (changes.length > 1 || entry.edge || verbBody) {
      setConfirming(true);
      return;
    }
    putBack.mutate({ kind, id, auditId: entry.id, version });
  };

  return (
    <span className="entry-undo">
      <Button
        variant="ghost"
        reason={upFront}
        pending={putBack.isPending}
        busyLabel={t("history.undo.busy")}
        onClick={press}
      >
        {t(words.label)}
      </Button>
      {refused && <span>{refused}</span>}
      <ConfirmModal
        open={confirming}
        onClose={() => setConfirming(false)}
        title={t(words.title)}
        confirmLabel={t(words.label)}
        pending={putBack.isPending}
        onConfirm={() =>
          putBack.mutate({ kind, id, auditId: entry.id, version })
        }
      >
        <div>
          <p>
            {verbBody
              ? t(verbBody)
              : entry.edge
                ? t("history.undo.confirmEdgeBody", {
                    other: entry.edge.other_label ?? t("ref.nameLoadFailed"),
                  })
                : plural(words.body, changes.length, {
                    count: formatNumber(changes.length, locale),
                  })}
          </p>
          <ul className="entry-fields">
            {changes.map((change) => (
              <li key={change.field} className="entry-field">
                <span>{historyFieldLabel(change.field, t)}</span>
                <span>
                  {historyValue(
                    change.field,
                    change.oldValue,
                    { currency, locale, zone: readerZone },
                    change.oldPrecision,
                  ) ?? t("history.cleared")}
                </span>
              </li>
            ))}
          </ul>
        </div>
      </ConfirmModal>
    </span>
  );
}

function HistoryEntryRow({
  entry,
  kind,
  id,
  locale,
  currency,
  restore,
  note,
  intent,
}: Readonly<{
  entry: AuditHistoryEntry;
  kind: EntityKind;
  id: string;
  locale: ReturnType<typeof useLocale>["locale"];
  currency: string | null | undefined;
  restore: RecordRestore | undefined;
  // What this row is to the rows around it, when the sentence the server wrote
  // cannot say it: that a reversal undid something older than this page, or
  // that the change on this row has since been undone by the row above it.
  note?: string;
  intent?: PressIntent;
}>) {
  const t = useT();
  const viewerId = useViewerId();
  const readerZone = useViewerZone();
  // An edge entry's images are the LINK's columns, not this record's, so it has
  // no field changes to draw or to name in a confirm — the sentence the read
  // wrote and the edge block below are the whole of what this row says.
  const edge = entry.edge;
  const changes = entryFieldChanges(entry);
  return (
    <li>
      <span className="tl-body">
        <span className="tl-title">{historyLine(entry, t)}</span>
        <span className="tl-meta">
          <span>{formatDateTime(entry.occurred_at, locale, readerZone)}</span>
          <ProvenanceTag
            provenance={provenanceOfEntry(entry, viewerId)}
            // The design system has no record lookups, so the resolved name
            // has to be handed in. The read path resolves it for exactly this:
            // without it the chip says a contact entered the row without
            // claiming which one, which is the same "nobody to ask" the
            // sentence above was fixed to avoid.
            renderUser={() => entry.actor_name}
          />
          {note && <span className="t-caption">{note}</span>}
        </span>
        {edge ? (
          <HistoryEdgeDetail edge={edge} />
        ) : (
          <EntryFieldDetail changes={changes} currency={currency} kind={kind} />
        )}
        {restore && (
          <UndoButton
            entry={entry}
            kind={kind}
            id={id}
            changes={changes}
            currency={currency}
            restore={restore}
            intent={intent}
          />
        )}
      </span>
    </li>
  );
}

export function RecordHistory({
  kind,
  id,
  currency,
  restore,
}: Readonly<{
  kind: EntityKind;
  id: string;
  // The record's ISO currency, which is what gives a minor-unit column in the
  // detail below a row its scale.
  currency?: string | null;
  // What a change put back needs from the record. Absent on a surface that
  // reads the history without holding the record — no version to pin the
  // write with, so no button.
  restore?: RecordRestore;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const query = useRecordHistory(kind, id);
  const entries = query.data?.pages.flatMap((page) => page.data) ?? [];
  const left = useLeftBehind(kind, id);
  const panelRestore = restore && { ...restore, onLeftBehind: left.report };

  // Honest state matrix (§3a): the pending/error halves are QueryStates'
  // (shared with FieldHistoryTimeline and QueryGate); empty vs. the list is
  // this component's own success rendering.
  let body: ReactNode;
  if (entries.length === 0) {
    body = <EmptyState>{t("history.empty")}</EmptyState>;
  } else {
    body = (
      <>
        {/* `timeline-plain`: these rows carry their date inline rather than
            in the chronicle's gutter, so they opt out of its column grid. */}
        <ul className="timeline timeline-plain">
          {historyRows(entries).map((row) =>
            row.kind === "pair" ? (
              <ReversalPairRow
                key={row.reversal.id}
                row={row}
                currency={currency}
              >
                <HistoryEntryRow
                  entry={row.reversal}
                  kind={kind}
                  id={id}
                  locale={locale}
                  currency={currency}
                  restore={panelRestore}
                  intent="redo"
                />
                <HistoryEntryRow
                  entry={row.reversed}
                  kind={kind}
                  id={id}
                  locale={locale}
                  currency={currency}
                  restore={panelRestore}
                  note={t("history.reversal.undoneBy", {
                    undoer: actorName(row.reversal.actor_name, t),
                  })}
                />
              </ReversalPairRow>
            ) : (
              <HistoryEntryRow
                key={row.entry.id}
                entry={row.entry}
                kind={kind}
                id={id}
                locale={locale}
                currency={currency}
                restore={panelRestore}
                note={
                  row.kind === "unpairedReversal"
                    ? t("history.reversal.unpaired")
                    : undefined
                }
                intent={row.kind === "unpairedReversal" ? "redo" : undefined}
              />
            ),
          )}
        </ul>
        <LoadMoreButton query={query} />
      </>
    );
  }

  return (
    <Card className="history-card">
      <LeftBehindNotice count={left.count} />
      <QueryStates query={query} pendingLabel={t("tab.timeline")}>
        {body}
      </QueryStates>
    </Card>
  );
}

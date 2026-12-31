// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a Live List's filter reads against one record: each clause judged by the
// same SQL that decides who is a member, with the record's own value beside it
// — or "hidden" where the reader may not see that value. The value is read the
// same way in a member table's filter columns, so the two never disagree.

import { Check, CircleHelp, X } from "../design-system/icons";
import { isRealCalendarDay } from "../format/calendarday";
import {
  calendarDaysBetween,
  displayDay,
  formatNumber,
} from "../format/format";
import { INDUSTRY_FIELD, industryWords } from "../format/industry";
import { type Locale, useLocale, usePlural, useT } from "../i18n";
import {
  type FilterVocabulary,
  useFilterVocabulary,
  type VocabularyField,
} from "../lib/filterdata";
import type {
  ListClauseVerdict,
  ListExplanation,
  ListLinkedValue,
  ListRecordType,
} from "../lib/lists.queries";
import { useMemberNames } from "../lib/membernames";
import type { FilterOp } from "../lib/segmentpredicate";
import { useViewerZone } from "../lib/viewerzone";
import { clauseWords, useSentenceWords } from "./filtersentence";
import { referencedIdsOfClauses } from "./filtersentence.names";
import { moneyText } from "./filtersentence.values";
import "./listexplain.css";

/** Whether a Live List selects the record, and each clause's verdict. */
export function LiveExplanation({
  entityType,
  why,
}: Readonly<{ entityType: ListRecordType; why: ListExplanation }>) {
  const t = useT();
  return (
    <div className="lists-why">
      <p className="lists-why-verdict">
        {why.member
          ? t("lists.why.liveMember")
          : why.eligible === false
            ? t("lists.why.notEligible")
            : t("lists.why.liveNotMember")}
      </p>
      {why.clauses && <Verdict node={why.clauses} entityType={entityType} />}
    </div>
  );
}

function VerdictMark({ result }: Readonly<{ result: boolean | null }>) {
  const t = useT();
  if (result === true) {
    return <Check aria-label={t("lists.why.met")} className="lists-why-met" />;
  }
  if (result === false) {
    // ds:ignore a verdict glyph drawn in the ink, not a failure line
    return <X aria-label={t("lists.why.unmet")} className="lists-why-unmet" />;
  }
  return (
    <CircleHelp
      aria-label={t("lists.why.unknown")}
      className="lists-why-unknown"
    />
  );
}

function Verdict({
  node,
  entityType,
}: Readonly<{ node: ListClauseVerdict; entityType: ListRecordType }>) {
  const t = useT();
  const vocabulary = useFilterVocabulary(entityType);
  const field = vocabularyField(vocabulary.data, node.field);
  const words = useSentenceWords(
    referencedIdsOfClauses(
      [{ field: node.field ?? "", operand: node.operand }],
      vocabulary.data?.fields,
    ),
  );
  const valueText = useFieldValueText(entityType, colleaguesIn(field, node));
  if (node.join) {
    return (
      <div className="lists-why-group">
        <p className="t-caption">
          <VerdictMark result={node.result} />
          {node.join === "and" ? t("lists.why.all") : t("lists.why.any")}
        </p>
        <ul className="lists-why-clauses">
          {(node.children ?? []).map((child, index) => (
            // Clauses have no identity of their own; their place is it.
            // biome-ignore lint/suspicious/noArrayIndexKey: a clause is its position in the tree
            <li key={index}>
              <Verdict node={child} entityType={entityType} />
            </li>
          ))}
        </ul>
      </div>
    );
  }
  const clause = clauseWords(
    {
      field: node.field ?? "",
      op: (node.op ?? "eq") as FilterOp,
      operand: node.operand,
    },
    vocabulary.data?.fields,
    words,
  );
  return (
    <p className="lists-why-clause">
      <VerdictMark result={node.result} />
      <span>
        {clause.field}
        {clause.op !== undefined && ` ${clause.op}`}
        {clause.operand !== undefined && (
          <>
            {" "}
            <strong>{clause.operand}</strong>
          </>
        )}
      </span>
      <span className="t-caption">
        {node.hidden
          ? t("lists.why.hidden")
          : t("lists.why.value", {
              value:
                node.linked === undefined
                  ? scalarValueText(node, valueText, t)
                  : linkedText(node.linked, t, node.linked_truncated),
            })}
      </span>
      {clause.note !== undefined && (
        <span className="t-caption">{clause.note}</span>
      )}
    </p>
  );
}

function scalarValueText(
  node: ListClauseVerdict,
  valueText: (name: string, raw: string) => string,
  t: ReturnType<typeof useT>,
): string {
  return node.value == null
    ? t("lists.why.empty")
    : (node.value_label ?? valueText(node.field ?? "", node.value));
}

/**
 * What a link field holds on a record.
 * It shows the names of the rows it links, a hidden entry as the hidden word,
 * and an empty link as empty. The member table reads a link cell through this
 * too, so the two screens agree. A reading the server cut ends with a note
 * that more exist.
 */
export function linkedText(
  linked: readonly ListLinkedValue[],
  t: ReturnType<typeof useT>,
  truncated = false,
): string {
  if (linked.length === 0) {
    return t("lists.why.empty");
  }
  const shown = linked
    .map((one) =>
      one.hidden ? t("lists.why.hidden") : (one.label ?? one.value),
    )
    .join(", ");
  return truncated ? `${shown}, ${t("lists.why.moreLinked")}` : shown;
}

/**
 * How a filter field's value on a record reads, as the server states it in a
 * why or a member's `values`: money in the field's currency, a day as how long
 * ago it was, a yes/no as words, a user by name, anything else as given.
 * `userIds` are the colleagues the caller will ask about, named by id up front
 * because the returned function cannot call a hook per value. Disabled, it
 * reads nothing and every value reads as given.
 */
export function useFieldValueText(
  entityType: ListRecordType,
  userIds: readonly string[],
  enabled = true,
) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const vocabulary = useFilterVocabulary(entityType, enabled);
  const users = useMemberNames(enabled ? userIds : []);
  return (name: string, raw: string): string => {
    const field = vocabularyField(vocabulary.data, name);
    switch (field?.type) {
      case "date":
        return dayText(raw, plural, t, locale, zone) ?? raw;
      case "boolean":
        return raw === "true" ? t("filters.yes") : t("filters.no");
      case "currency":
        // Minor units without their currency would read as the amount.
        return field.currency
          ? (moneyText(raw, field.currency, locale) ?? raw)
          : t("filters.sentence.pendingValue");
      default:
        return plainValueText(name, raw, field, users, t);
    }
  };
}

// A value with no kind-specific reading: an industry code in the reader's
// words, a colleague by name, anything else as stored.
function plainValueText(
  name: string,
  raw: string,
  field: VocabularyField | undefined,
  users: ReadonlyMap<string, string>,
  t: ReturnType<typeof useT>,
): string {
  if (name === INDUSTRY_FIELD) {
    return industryWords(t, raw);
  }
  return field?.references === "app_user" ? (users.get(raw) ?? raw) : raw;
}

// The colleague a clause's value names, when its field references one.
function colleaguesIn(
  field: VocabularyField | undefined,
  node: ListClauseVerdict,
): string[] {
  return field?.references === "app_user" && node.value ? [node.value] : [];
}

/**
 * The vocabulary's entry for a field. An answer without `fields` finds none
 * rather than taking the page down: the field then reads by its name.
 */
export function vocabularyField(
  vocabulary: FilterVocabulary | undefined,
  name: string | undefined,
): VocabularyField | undefined {
  return (vocabulary?.fields ?? []).find((f) => f.name === name);
}

/** A calendar day ("2026-08-10") as how far it lies from today. */
function dayText(
  raw: string,
  plural: ReturnType<typeof usePlural>,
  t: ReturnType<typeof useT>,
  locale: Locale,
  zone: string,
): string | undefined {
  const named = raw.slice(0, 10);
  if (!isRealCalendarDay(named)) {
    return undefined;
  }
  const days = calendarDaysBetween(displayDay(named, zone), new Date(), zone);
  if (days === 0) {
    return t("lists.why.today");
  }
  const key = days > 0 ? "lists.why.daysAgo" : "lists.why.inDays";
  return plural(key, Math.abs(days), {
    count: formatNumber(Math.abs(days), locale),
  });
}

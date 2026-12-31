// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef } from "react";
import { Button, Checkbox } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { EvidenceMark } from "../../design-system/evidencemark";
import {
  useClearOnEscape,
  useRowSelection,
} from "../../design-system/listselection";
import { SelectionBar, SelectionCount } from "../../design-system/selectionbar";
import { SourceQuote } from "../../design-system/sourcequote";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { type FactCheck, factFieldLabelKey } from "../../lib/factview";
import type { FactActs } from "./companyfactacts";
import {
  FactKindIcon,
  FactReason,
  FactVerbs,
  factWords,
  useFactSource,
} from "./companyfactparts";

const keyOf = (check: FactCheck) => check.fact.id;

/** The facts with a reason to look at them, to settle one by one or together. */
export function FactCheckList({
  checks,
  canEdit,
  acts,
  onOpenHistory,
}: Readonly<{
  checks: readonly FactCheck[];
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const picked = useRowSelection({ rows: checks, keyOf });
  return (
    <>
      {canEdit && <CheckBar checks={checks} picked={picked} acts={acts} />}
      <ul className="co-fact-checks" aria-label={t("co.facts.checkList")}>
        {checks.map((check) => (
          <CheckRow
            key={check.fact.id}
            check={check}
            ticked={picked.selected.has(check.fact.id)}
            onTick={canEdit ? (on) => picked.onChange([check], on) : undefined}
            acts={acts}
            onOpenHistory={onOpenHistory}
          />
        ))}
      </ul>
    </>
  );
}

function CheckBar({
  checks,
  picked,
  acts,
}: Readonly<{
  checks: readonly FactCheck[];
  picked: ReturnType<typeof useRowSelection<FactCheck>>;
  acts: FactActs;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const bar = useRef<HTMLDivElement>(null);
  useClearOnEscape(bar, picked.clear, ".chapter");
  const rows = picked.selectedRows;
  const facts = rows.map((check) => check.fact);
  // Confirming a value that contradicts its own field takes a press of its own.
  const confirmable = facts.filter((fact) => !fact.suspect_reason);
  const count = (n: number) => ({ count: formatNumber(n, locale) });
  const every = rows.length === checks.length;
  return (
    <div className="co-fact-bar">
      <SelectionBar inToolbar barRef={bar}>
        <Checkbox
          label={t("bulk.selectAll")}
          labelHidden={rows.length > 0}
          checked={every}
          indeterminate={rows.length > 0 && !every}
          onChange={() => picked.onChange(checks, !every)}
        />
        {rows.length > 0 && (
          <>
            <SelectionCount count={rows.length} />
            <span className="co-fact-bar-verbs">
              {confirmable.length > 0 && (
                <Button
                  pending={acts.bulk === "confirm"}
                  waiting={acts.bulk === "remove"}
                  busyLabel={t("co.facts.confirming")}
                  onClick={() => acts.confirmTicked(confirmable)}
                >
                  {plural(
                    "co.facts.confirmCount",
                    confirmable.length,
                    count(confirmable.length),
                  )}
                </Button>
              )}
              <Button
                pending={acts.bulk === "remove"}
                waiting={acts.bulk === "confirm"}
                busyLabel={t("co.facts.removing")}
                onClick={() => acts.removeTicked(facts)}
              >
                {plural(
                  "co.facts.removeCount",
                  facts.length,
                  count(facts.length),
                )}
              </Button>
            </span>
          </>
        )}
      </SelectionBar>
      {acts.fell && rows.length > 0 && (
        <ErrorLine>
          {plural(
            acts.fell.act === "confirm"
              ? "co.facts.notConfirmed"
              : "co.facts.notRemoved",
            acts.fell.count,
            count(acts.fell.count),
          )}
        </ErrorLine>
      )}
    </div>
  );
}

function CheckRow({
  check,
  ticked,
  onTick,
  acts,
  onOpenHistory,
}: Readonly<{
  check: FactCheck;
  ticked: boolean;
  // Absent for a reader who may not change the facts.
  onTick?: (on: boolean) => void;
  acts: FactActs;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const sourceOf = useFactSource();
  const { fact } = check;
  const value = factWords(fact, locale);
  return (
    <li
      className="co-fact-check arrival-focus"
      data-fact={fact.id}
      data-ticked={ticked || undefined}
      tabIndex={-1}
    >
      {onTick && (
        <Checkbox
          className="co-fact-pick"
          label={t("bulk.selectRow", { name: value })}
          labelHidden
          checked={ticked}
          onChange={() => onTick(!ticked)}
        />
      )}
      <div className="co-fact-check-body">
        <p className="co-fact-check-head">
          <strong className="co-fact-value">
            <EvidenceMark
              value={value}
              source={sourceOf(fact)}
              onOpenHistory={onOpenHistory}
            />
          </strong>
          <span className="co-fact-of">
            <FactKindIcon field={fact.field} />
            {t(factFieldLabelKey(fact.field))}
          </span>
        </p>
        <FactReason check={check} />
        <SourceQuote
          quiet
          snippet={fact.evidence_snippet}
          value={fact.value}
          className="co-fact-quote"
        />
      </div>
      {onTick && <FactVerbs fact={fact} acts={acts} flagged inList />}
      <div className="co-fact-check-error">
        <ErrorLine error={acts.refused.get(fact.id)} />
      </div>
    </li>
  );
}

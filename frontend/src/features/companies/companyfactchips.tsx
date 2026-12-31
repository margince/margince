// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type MouseEvent, useId } from "react";
import { flushSync } from "react-dom";
import { Badge, Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  type FactCheck,
  type FactKind,
  factKindGroupLabelKey,
  factKindLabelKey,
  factKinds,
} from "../../lib/factview";
import { usePhoneViewport } from "../../lib/viewport";
import type { FactActs } from "./companyfactacts";
import { factElement } from "./companyfactfocus";
import { type CompanyFact, FactKindIcon } from "./companyfactparts";
import { type FactFace, FactPress } from "./companyfactpopover";

const CHIP_CAP = 8;
const CHIP_CAP_PHONE = 5;
const LINE_CAP = 3;

type Shared = Readonly<{
  checks: ReadonlyMap<string, FactCheck>;
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
}>;

/** Every given fact, one row per kind under four groups. */
export function FactGroups({
  facts,
  capped,
  expanded,
  onExpand,
  ...shared
}: Shared &
  Readonly<{
    facts: readonly CompanyFact[];
    // Off while a search runs: a match behind "+n more" is a match not shown.
    capped: boolean;
    expanded: ReadonlySet<CompanyFact["field"]>;
    onExpand: (field: CompanyFact["field"]) => void;
  }>) {
  const t = useT();
  const { locale } = useLocale();
  return factKinds(facts, locale).map((group) => (
    <div key={group.id} className="co-fact-group">
      <Heading size="small" as="h3">
        {t(factKindGroupLabelKey(group.id))}
      </Heading>
      {group.kinds.map((kind) => (
        <KindRow
          key={kind.field}
          kind={kind}
          capped={capped}
          expanded={expanded.has(kind.field)}
          onExpand={() => onExpand(kind.field)}
          {...shared}
        />
      ))}
    </div>
  ));
}

function KindRow({
  kind,
  capped,
  expanded,
  onExpand,
  checks,
  canEdit,
  acts,
  onOpenHistory,
}: Shared &
  Readonly<{
    kind: FactKind;
    capped: boolean;
    expanded: boolean;
    onExpand: () => void;
  }>) {
  const t = useT();
  const { locale } = useLocale();
  const nameId = useId();
  const phone = usePhoneViewport();
  const face: FactFace = kind.field === "quantified_outcome" ? "line" : "chip";
  const chips = phone ? CHIP_CAP_PHONE : CHIP_CAP;
  const cap = face === "line" ? LINE_CAP : chips;
  const count = kind.facts.length;
  const folds = capped && count > cap;
  const shown = folds && !expanded ? kind.facts.slice(0, cap) : kind.facts;
  return (
    <div className="co-fact-kind">
      <p className="co-fact-kind-name" id={nameId}>
        <FactKindIcon field={kind.field} />
        <span>{t(factKindLabelKey(kind.field))}</span>
        {count > 1 && <Badge job="count">{formatNumber(count, locale)}</Badge>}
      </p>
      <ul className={`co-fact-${face}s`} aria-labelledby={nameId}>
        {shown.map((fact) => (
          <li key={fact.id} data-fact={fact.id}>
            <FactPress
              fact={fact}
              check={checks.get(fact.id)}
              face={face}
              canEdit={canEdit}
              acts={acts}
              onOpenHistory={onOpenHistory}
            />
          </li>
        ))}
        {folds && (
          <li>
            <FoldVerb
              kind={kind}
              hidden={count - cap}
              expanded={expanded}
              firstHidden={kind.facts[cap]?.id}
              onPress={onExpand}
            />
          </li>
        )}
      </ul>
    </div>
  );
}

function FoldVerb({
  kind,
  hidden,
  firstHidden,
  expanded,
  onPress,
}: Readonly<{
  kind: FactKind;
  hidden: number;
  firstHidden?: string;
  expanded: boolean;
  onPress: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const name = t(factKindLabelKey(kind.field));
  const count = formatNumber(hidden, locale);
  const press = (event: MouseEvent<HTMLButtonElement>) => {
    const button = event.currentTarget;
    flushSync(onPress);
    // Folding a long row can leave the button above the window.
    if (expanded) button.scrollIntoView?.({ block: "nearest" });
    else if (firstHidden) factElement(button, firstHidden)?.focus();
  };
  return (
    <Button
      variant="link"
      className="co-fact-fold"
      aria-expanded={expanded}
      aria-label={
        expanded
          ? t("co.facts.fewerOf", { kind: name })
          : plural("co.facts.moreOf", hidden, { count, kind: name })
      }
      onClick={press}
    >
      {expanded
        ? t("co.facts.showLess")
        : plural("tasks.moreLinks", hidden, { count })}
    </Button>
  );
}

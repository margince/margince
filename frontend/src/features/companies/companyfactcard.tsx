// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef, useState } from "react";
import type { components } from "../../api/schema";
import { Button, EmptyState, Skeleton } from "../../design-system/atoms";
import { SearchField } from "../../design-system/field";
import { FilterPills } from "../../design-system/filterpills";
import { Check, ListChecks, Search } from "../../design-system/icons";
import { PanelBody } from "../../design-system/panel";
import { useLocale, useT } from "../../i18n";
import {
  type FactCheck,
  factChecks,
  factMatches,
  isConfirmedFact,
} from "../../lib/factview";
import type { FactActs } from "./companyfactacts";
import { FactCheckList } from "./companyfactcheck";
import { FactGroups } from "./companyfactchips";
import type { CompanyFact } from "./companyfactparts";
import { SiteReadNotice } from "./companydeepread";

export type FactFilter = "all" | "check" | "confirmed";

/** What the reader looks at: the filter, the search and the unfolded kinds. */
export function useFactView() {
  const [filter, setFilter] = useState<FactFilter>("all");
  const [query, setQuery] = useState("");
  const [expanded, setExpanded] = useState<ReadonlySet<CompanyFact["field"]>>(
    new Set(),
  );
  return {
    filter,
    setFilter,
    query,
    setQuery,
    expanded,
    fold: (field: CompanyFact["field"]) =>
      setExpanded((held) => {
        const next = new Set(held);
        if (!next.delete(field)) next.add(field);
        return next;
      }),
    /** Widens the view until the given fact is drawn. */
    reveal: (fact: CompanyFact) => {
      setFilter("all");
      setQuery("");
      setExpanded((held) => new Set([...held, fact.field]));
    },
  };
}

export type FactView = ReturnType<typeof useFactView>;

/** The card under the chapter head: its toolbar, the read's notice, the facts. */
export function FactsCard({
  facts,
  report,
  view,
  canEdit,
  acts,
  onOpenHistory,
}: Readonly<{
  facts: readonly CompanyFact[];
  report: components["schemas"]["SiteReadReport"] | null | undefined;
  view: FactView;
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const search = useRef<HTMLInputElement>(null);
  const checks = factChecks(facts, locale);
  const notice = report ? <SiteReadNotice report={report} /> : null;
  if (facts.length === 0) {
    return (
      <>
        {notice}
        <PanelBody>
          <EmptyState glyph={ListChecks}>{t("co.facts.empty")}</EmptyState>
        </PanelBody>
      </>
    );
  }
  const query = view.query.trim();
  const matches = (fact: CompanyFact) =>
    query === "" || factMatches(fact, query, t);
  return (
    <>
      <div className="co-fact-toolbar">
        <SearchField
          ref={search}
          aria-label={t("co.facts.search")}
          placeholder={t("co.facts.search")}
          value={view.query}
          onChange={(event) => view.setQuery(event.target.value)}
        />
        <FilterPills
          label={t("co.facts.filterLabel")}
          value={view.filter}
          onChange={(next) => {
            acts.forget();
            view.setFilter(next);
          }}
          pills={[
            { value: "all", label: t("list.viewAll"), count: facts.length },
            {
              value: "check",
              label: t("contact.chapter.toCheck"),
              count: checks.length,
              mark: checks.length > 0 ? "check" : undefined,
            },
            {
              value: "confirmed",
              label: t("contact.enriched.confirmed"),
              count: facts.filter(isConfirmedFact).length,
            },
          ]}
        />
      </div>
      {notice}
      <FactsInView
        facts={facts.filter(matches)}
        checks={checks}
        view={view}
        query={query}
        onClearSearch={() => {
          view.setQuery("");
          search.current?.focus();
        }}
        canEdit={canEdit}
        acts={acts}
        onOpenHistory={onOpenHistory}
      />
    </>
  );
}

const NOTHING_LEFT = {
  all: "co.facts.empty",
  check: "co.facts.checkEmpty",
  confirmed: "co.facts.confirmedEmpty",
} as const;

function FactsInView({
  facts,
  checks,
  view,
  query,
  onClearSearch,
  canEdit,
  acts,
  onOpenHistory,
}: Readonly<{
  facts: readonly CompanyFact[];
  checks: readonly FactCheck[];
  view: FactView;
  query: string;
  onClearSearch: () => void;
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const held = new Set(facts.map((fact) => fact.id));
  const rows = checks.filter((check) => held.has(check.fact.id));
  const shown =
    view.filter === "confirmed" ? facts.filter(isConfirmedFact) : facts;
  const count = view.filter === "check" ? rows.length : shown.length;
  if (count === 0) {
    return (
      <PanelBody>
        {query ? (
          <EmptyState
            glyph={Search}
            action={
              <Button variant="link" onClick={onClearSearch}>
                {t("table.clearSearch")}
              </Button>
            }
          >
            {t("search.empty", { q: query })}
          </EmptyState>
        ) : (
          <EmptyState glyph={Check}>{t(NOTHING_LEFT[view.filter])}</EmptyState>
        )}
      </PanelBody>
    );
  }
  return view.filter === "check" ? (
    <FactCheckList
      checks={rows}
      canEdit={canEdit}
      acts={acts}
      onOpenHistory={onOpenHistory}
    />
  ) : (
    <FactGroups
      facts={shown}
      checks={new Map(checks.map((check) => [check.fact.id, check]))}
      capped={query === ""}
      expanded={view.expanded}
      onExpand={view.fold}
      canEdit={canEdit}
      acts={acts}
      onOpenHistory={onOpenHistory}
    />
  );
}

const PENDING_KINDS = [
  { kind: "first", chips: ["6rem", "9rem", "7rem", "11rem"] },
  { kind: "second", chips: ["10rem", "8rem", "6rem"] },
  { kind: "third", chips: ["7rem", "7rem", "9rem", "5rem"] },
] as const;

/** The card before its facts arrive, at the height and rhythm they take. */
export function FactsPending() {
  const t = useT();
  return (
    <>
      <div className="co-fact-toolbar">
        <Skeleton
          width="min(100%, 20rem)"
          height="var(--controlHeight)"
          label={t("co.chapter.facts")}
        />
      </div>
      <div className="co-fact-group">
        {PENDING_KINDS.map(({ kind, chips }) => (
          <div key={kind} className="co-fact-kind">
            <Skeleton width="7rem" />
            <div className="co-fact-chips">
              {chips.map((width, place) => (
                <Skeleton
                  // The bars of one row never move or change.
                  key={`${kind}-${place + 1}`}
                  width={width}
                  height={26}
                />
              ))}
            </div>
          </div>
        ))}
      </div>
    </>
  );
}

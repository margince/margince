// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import {
  BadgeCheck,
  CalendarDays,
  MapPin,
  Users,
} from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { sizeBandRange } from "../../format/sizeband";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import {
  canonical,
  factFieldLabelKey,
  factKindLabelKey,
} from "../../lib/factview";
import { bestFact } from "./bestfact";
import { factWords } from "./companyfactparts";
import "./companyprofilechapter.css";

type Company = components["schemas"]["Company"];
type CompanyFact = components["schemas"]["CompanyFact"];
type FigureKey =
  | "founded_year"
  | "employee_range"
  | "location"
  | "certification";

type Figure = Readonly<{ key: FigureKey; label: string; value: string }>;

const FIGURE_ICONS: Readonly<Record<FigureKey, ReactNode>> = {
  founded_year: <CalendarDays />,
  employee_range: <Users />,
  location: <MapPin />,
  certification: <BadgeCheck />,
};

/**
 * The company at a glance, absent while fewer than two figures are known. Not a
 * plate `StatStrip`: that sets the name over the figure and has no place for the
 * icon.
 */
export function KeyFigures({
  company,
  facts,
}: Readonly<{ company: Company; facts: readonly CompanyFact[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const figures = keyFigures(company, facts, t, locale);
  if (figures.length < 2) {
    return null;
  }
  return (
    <section className="co-figures-strip" aria-label={t("co.profile.figures")}>
      <dl className="co-figures">
        {figures.map((figure) => (
          <div key={figure.key} className="co-figure">
            <dt className="co-figure-name">
              <IconTile icon={FIGURE_ICONS[figure.key]} />
              <span className="t-caption co-figure-label">{figure.label}</span>
            </dt>
            <dd className="co-figure-value t-num">{figure.value}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

export function keyFigures(
  company: Pick<Company, "size_band">,
  facts: readonly CompanyFact[],
  t: Translator,
  locale: Locale,
): Figure[] {
  const sound = facts.filter((fact) => !fact.suspect_reason);
  const read = bestFact(facts, "employee_range");
  // The company's own band wins: the side column shows it, so the two agree.
  const employees = company.size_band
    ? sizeBandRange(company.size_band, locale)
    : read && factWords(read, locale);
  return [
    stated("founded_year", bestFact(facts, "founded_year")?.value, t),
    stated("employee_range", employees, t),
    counted("location", sound, t, locale),
    counted("certification", sound, t, locale),
  ].filter((figure) => figure !== undefined);
}

function stated(
  key: FigureKey,
  value: string | undefined,
  t: Translator,
): Figure | undefined {
  return value ? { key, label: t(factFieldLabelKey(key)), value } : undefined;
}

function counted(
  key: FigureKey,
  facts: readonly CompanyFact[],
  t: Translator,
  locale: Locale,
): Figure | undefined {
  const values = facts
    .filter((fact) => fact.field === key)
    .map((fact) => canonical(fact.value));
  const count = new Set(values).size;
  if (count === 0) {
    return undefined;
  }
  const label = count === 1 ? factFieldLabelKey(key) : factKindLabelKey(key);
  return { key, label: t(label), value: formatNumber(count, locale) };
}

/** A line icon in a soft accent square, for looks only. */
export function IconTile({ icon }: Readonly<{ icon: ReactNode }>) {
  return (
    <span className="co-icon-tile" aria-hidden="true">
      {icon}
    </span>
  );
}

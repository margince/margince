// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import {
  BadgeCheck,
  Building2,
  Calendar,
  Cog,
  Globe,
  Handshake,
  Languages,
  type LineIcon,
  ListChecks,
  Mail,
  MapPin,
  Package,
  Phone,
  Target,
  TrendingUp,
  TriangleAlert,
  Users,
  UsersRound,
  Wrench,
} from "../../design-system/icons";
import { provenanceOf } from "../../design-system/provenanceof";
import type { EvidenceMarkSource } from "../../design-system/sourcereceipt";
import { formatDateAbbrev } from "../../format/format";
import { sizeBandRange } from "../../format/sizeband";
import { type Locale, useLocale, useT } from "../../i18n";
import {
  type FactCheck,
  factCheckLabel,
  isConfirmedFact,
} from "../../lib/factview";
import { useViewerZone } from "../../lib/viewerzone";
import { derivedSource } from "./evidencesource";
import { isStandingClaim } from "./evidenceverdict";
import "./companyfacts.css";

export type CompanyFact = components["schemas"]["CompanyFact"];

const KIND_ICONS: Partial<Record<CompanyFact["field"], LineIcon>> = {
  product: Package,
  service: Wrench,
  capability: Cog,
  named_customer: Building2,
  served_industry: Target,
  geography: Globe,
  company_size: Users,
  language: Languages,
  certification: BadgeCheck,
  partner: Handshake,
  quantified_outcome: TrendingUp,
  founded_year: Calendar,
  employee_range: UsersRound,
  location: MapPin,
  phone: Phone,
  contact_email: Mail,
};

export function FactKindIcon({
  field,
}: Readonly<{ field: CompanyFact["field"] }>) {
  const Icon = KIND_ICONS[field] ?? ListChecks;
  return <Icon size={16} aria-hidden="true" />;
}

/** The value as a reader meets it: a headcount band takes their digit grouping. */
export function factWords(fact: CompanyFact, locale: Locale): string {
  return fact.field === "employee_range"
    ? sizeBandRange(fact.value, locale)
    : fact.value;
}

/** Where one fact came from, dated by the day. */
export function useFactSource(): (fact: CompanyFact) => EvidenceMarkSource {
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (fact) => ({
    ...(derivedSource(fact, locale, zone) ?? {
      provenance: provenanceOf(fact.captured_by),
    }),
    value: fact.value,
    at: formatDateAbbrev(fact.retrieved_at ?? fact.updated_at, locale, zone),
  });
}

export function FactReason({ check }: Readonly<{ check: FactCheck }>) {
  const t = useT();
  return (
    <p className="co-fact-reason">
      <TriangleAlert size={14} aria-hidden="true" />
      <span>{factCheckLabel(check, t)}</span>
    </p>
  );
}

/** What the chapter can do to its facts; see `useFactActs`. */
export type FactVerbActs = Readonly<{
  busy: ReadonlyMap<string, "confirm" | "remove">;
  confirm: (facts: readonly CompanyFact[]) => Promise<boolean>;
  correct: (fact: CompanyFact) => void;
  remove: (facts: readonly CompanyFact[]) => void;
}>;

/**
 * Confirm, Correct and Remove for one fact. A value that contradicts its own
 * field leads with Correct, and only its open receipt still offers Confirm.
 */
export function FactVerbs({
  fact,
  acts,
  flagged,
  inList = false,
  onConfirmed,
  onLeave,
}: Readonly<{
  fact: CompanyFact;
  acts: FactVerbActs;
  // A reason to check the fact is open, and a confirm is what settles it.
  flagged: boolean;
  inList?: boolean;
  onConfirmed?: () => void;
  // Runs before a verb that opens a dialog, so a panel holding the verbs closes.
  onLeave?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const value = factWords(fact, locale);
  const running = acts.busy.get(fact.id);
  const suspect = Boolean(fact.suspect_reason);
  const settled = isConfirmedFact(fact) || (isStandingClaim(fact) && !flagged);
  const confirm = settled ? null : (
    <Button
      key="confirm"
      aria-label={t("co.facts.confirmNamed", { value })}
      pending={running === "confirm"}
      waiting={running === "remove"}
      onClick={async () => {
        if (await acts.confirm([fact])) onConfirmed?.();
      }}
    >
      {t("evidence.confirm")}
    </Button>
  );
  const correct = (
    <Button
      key="correct"
      aria-label={t("co.facts.correctNamed", { value })}
      waiting={running !== undefined}
      onClick={() => {
        onLeave?.();
        acts.correct(fact);
      }}
    >
      {t("evidence.correct")}
    </Button>
  );
  return (
    <div className="co-fact-verbs">
      {suspect ? [correct, inList ? null : confirm] : [confirm, correct]}
      <Button
        aria-label={t("co.facts.remove", { value })}
        waiting={running !== undefined}
        onClick={() => {
          onLeave?.();
          acts.remove([fact]);
        }}
      >
        {t("co.facts.removeConfirm")}
      </Button>
    </div>
  );
}

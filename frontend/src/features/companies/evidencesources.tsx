// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import type { Cited, OpenReceipt } from "../../components/citations";
import {
  type CitationChip,
  chipLabel,
  citationChips,
  dedupeCited,
  dedupeMessages,
  doorOf,
  emailOf,
  RECEIPT_CITATIONS,
} from "../../components/citations.chips";
import { interactionGlyph } from "../../components/interactionchrome";
import { RECORD_CHIP_ICONS } from "../../components/recordlinks";
import {
  Building2,
  FileText,
  type LineIcon,
  User,
} from "../../design-system/icons";
import { PeekCard, type PeekContent, usePeek } from "../../design-system/peek";
import { Popover } from "../../design-system/popover";
import { SourceLink } from "../../design-system/sourcelink";
import { activityDayNearYear } from "../../format/activitywhen";
import { foldForSearch } from "../../format/collate";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import "./evidencesources.css";

type Source = Readonly<{
  key: string;
  icon: LineIcon;
  /** What the line prints: the record, and the date the evidence carries. */
  label: string;
  /** The record's name, where the words above it said it already. */
  unprinted?: string;
  /** The record's own words, then where they came from. */
  words: readonly string[];
  open?: () => void;
}>;

/** A date the evidence carries, with how to read it. */
type Dated = Readonly<{
  at: string;
  precision: components["schemas"]["OccurredPrecision"];
}>;

type Reading = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  now: Date;
  /** The words the evidence stands under. */
  said: string;
  dated?: Dated;
}>;

type Doors = Readonly<{
  onOpenEmail?: (activityId: string) => void;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt?: OpenReceipt;
}>;

/**
 * What an action rests on, as one quiet line of openable sources. A name `said`
 * holds is spoken and shown on hover or focus, but not printed again.
 */
export function EvidenceSources({
  evidence,
  said,
  now,
  dated,
  nameOf,
  ...doors
}: Readonly<{
  evidence: readonly Cited[];
  said: string;
  now: Date;
  /** A citation carries no precision, so the one known for its date comes along. */
  dated?: Dated;
  /** The record's own name, from a page that already holds it. */
  nameOf?: (
    entityType: Cited["entity_type"],
    entityId: string,
  ) => string | undefined;
}> &
  Doors) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const reading = { t, locale, zone, now, said, dated };
  const named = evidence.map((cited) => ({
    ...cited,
    name: cited.name ?? nameOf?.(cited.entity_type, cited.entity_id),
  }));
  const receipts = { ...doors, siblings: dedupeCited(evidence) };
  const chips = citationChips(
    named.filter((cited) => !emailOf(cited)),
    (cited) =>
      doorOf(cited.entity_type, cited.entity_id, receipts) !== undefined,
    (entityType) => RECEIPT_CITATIONS.has(entityType),
  );
  const sources = [
    ...dedupeMessages(named).flatMap((cited) =>
      messageSource(cited, doors, reading),
    ),
    ...chips.map((chip) =>
      recordSource(
        chip,
        chip.openable
          ? doorOf(chip.entityType, chip.entityId, receipts)
          : undefined,
        reading,
      ),
    ),
  ];
  return sources.map((source) => (
    <span key={source.key} className="evidence-source">
      <OneSource source={source} />
    </span>
  ));
}

function messageSource(
  cited: Cited,
  { onOpenEmail }: Doors,
  reading: Reading,
): Source[] {
  const summary = emailOf(cited);
  if (!summary) return [];
  const { t, locale, zone, now } = reading;
  const key = `email:${summary.activity_id}`;
  const icon = interactionGlyph("email");
  const day = activityDayNearYear(
    summary.occurred_at,
    summary.occurred_precision,
    locale,
    zone,
    now,
  );
  // A withheld message is named as one and gives up nothing else, whatever
  // else the answer carries.
  if (summary.display_status === "withheld") {
    const label = `${t("email.withheldSubject")}, ${day}`;
    return [{ key, icon, label, words: [] }];
  }
  const subject = summary.subject?.trim() || t("email.noSubject");
  const sender = summary.counterparty?.trim();
  return [
    {
      key,
      icon,
      ...printed(
        sender || subject,
        cited.origin ?? (sender ? subject : t("co.brief.cite.activity")),
        day,
        reading,
      ),
      words: distinct([subject, cited.quote ?? summary.preview]),
      open: onOpenEmail && (() => onOpenEmail(summary.activity_id)),
    },
  ];
}

const RECORD_ICONS: Partial<Record<Cited["entity_type"], LineIcon>> = {
  ...RECORD_CHIP_ICONS,
  contact: User,
  company: Building2,
};

function recordSource(
  chip: CitationChip,
  open: (() => void) | undefined,
  reading: Reading,
): Source {
  const { t, locale, zone, now, dated } = reading;
  const precision = dated?.at === chip.at ? dated?.precision : undefined;
  const day =
    chip.at &&
    activityDayNearYear(chip.at, precision ?? "instant", locale, zone, now);
  const kind = chipLabel({ ...chip, name: undefined }, t, locale);
  return {
    key: `${chip.entityType}:${chip.entityId ?? ""}`,
    icon: RECORD_ICONS[chip.entityType] ?? FileText,
    ...printed(chip.name, chip.origin ?? kind, day, reading),
    words: distinct([chip.quote, chip.origin]),
    open,
  };
}

// A name the row's words hold already gives its place to what the date is of.
function printed(
  name: string | undefined,
  instead: string,
  day: string | undefined,
  { said }: Reading,
): Pick<Source, "label" | "unprinted"> {
  const repeats = name && foldForSearch(said).includes(foldForSearch(name));
  return {
    label: [repeats || !name ? instead : name, day].filter(Boolean).join(", "),
    unprinted: repeats ? name : undefined,
  };
}

const distinct = (words: readonly (string | null | undefined)[]) => [
  ...new Set(words.flatMap((word) => word?.trim() || [])),
];

function OneSource({ source }: Readonly<{ source: Source }>) {
  const { icon: Icon, label, unprinted, words, open } = source;
  const [first, ...rest] = words;
  const content: PeekContent = {
    head: unprinted ?? label,
    headHidden: unprinted === undefined,
    items:
      first === undefined
        ? []
        : [{ key: "words", title: first, sub: rest.join(" · ") || undefined }],
  };
  const face = (
    <>
      {unprinted && <span className="sr-only">{`${unprinted}, `}</span>}
      {label}
    </>
  );
  const icon = <Icon aria-hidden="true" />;
  if (open) {
    return (
      <DoorSource content={content} icon={icon} open={open}>
        {face}
      </DoorSource>
    );
  }
  const plain = <SourceLink icon={icon}>{face}</SourceLink>;
  return content.items.length > 0 ? (
    <Popover onHover label={plain}>
      <PeekCard {...content} />
    </Popover>
  ) : (
    plain
  );
}

function DoorSource({
  content,
  icon,
  open,
  children,
}: Readonly<{
  content: PeekContent;
  icon: ReactNode;
  open: () => void;
  children: ReactNode;
}>) {
  const { ref, props, panel } = usePeek<HTMLSpanElement>({ content });
  return (
    <span ref={ref} {...props}>
      <SourceLink icon={icon} onOpen={open}>
        {children}
      </SourceLink>
      {panel}
    </span>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Plus } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { useT } from "../i18n";
import { readStored, STORAGE_KEYS, writeStored } from "../lib/storage";
import { usePhoneViewport } from "../lib/viewport";
import { Button } from "./atoms";
import { Disclosure } from "./disclosure";
import { FactList } from "./factlist";
import { Heading } from "./heading";
import { Panel, SectionHelp } from "./panel";
import "./recorddetails.css";

/**
 * One label/value pair. An `empty` row is not drawn. `block` puts the term
 * over a value that is a card, and `termHidden` keeps the term for a screen
 * reader alone. `icon` leads a Reach row in place of its term, which stays its
 * name and its tip. `meta` is a Reach row's quiet second line under the value:
 * its kind ("Work") and its marks. `note` is the same quiet line on any other
 * row, for what qualifies its value.
 */
export type DetailRow = Readonly<{
  key: string;
  term: ReactNode;
  value: ReactNode;
  empty?: boolean;
  block?: boolean;
  termHidden?: boolean;
  icon?: ReactNode;
  meta?: ReactNode;
  note?: ReactNode;
}>;

/**
 * Where a section stands, top to bottom: the key facts, the ways to reach the
 * record, the people of ours on it, then the system and reference data folded
 * behind More details.
 */
export type DetailTier = "facts" | "reach" | "people" | "more";

/** A missing way to reach the record, offered to an editor as "+ Add phone". */
export type DetailQuickAdd = Readonly<{
  key: string;
  label: string;
  onAdd: () => void;
}>;

/** A named group: its rows, then anything that is not a row. */
export type DetailSection = Readonly<{
  key: string;
  /** Left out, the section is a key fact. */
  tier?: DetailTier;
  label: string;
  /** What the group shows, behind a "?" beside its label. */
  help?: string;
  /** Leave it out for a reader who may not edit: the section then draws no Edit link. */
  edit?: Readonly<{ onEdit: () => void }>;
  rows?: readonly DetailRow[];
  children?: ReactNode;
  /** Pass only for a reader who may edit. */
  quickAdd?: readonly DetailQuickAdd[];
  /** The quiet line a section with nothing to show keeps its panel with. Left
   *  out, such a section draws nothing. */
  empty?: string;
}>;

const KEY_FACTS = 6;

type Tiers = Readonly<Record<DetailTier, readonly DetailSection[]>>;

/**
 * The details under a record's head, one panel per section, in four tiers that
 * every kind keeps in one order. A row with no value is not drawn, and a
 * section with nothing left to show draws nothing unless it names its `empty`
 * line. Past six key facts the rest join More details. On a phone, people,
 * lists and More details fold into one Details panel. `lists` holds the chips
 * of the lists the record is on; pass it only when there is one.
 */
export function RecordDetails({
  sections,
  lists,
}: Readonly<{
  sections: readonly DetailSection[];
  lists?: ReactNode;
}>) {
  const t = useT();
  const phone = usePhoneViewport();
  const tiers = tiersOf(sections);
  const listed: DetailSection[] = lists
    ? [
        {
          key: "lists",
          tier: "people",
          label: t("lists.record.title"),
          children: lists,
        },
      ]
    : [];
  const people = [...tiers.people, ...listed];
  const rest = [...people, ...tiers.more];
  return (
    <div className="recorddetails">
      {[...tiers.facts, ...tiers.reach].map((section) => (
        <DetailPanel key={section.key} section={section} />
      ))}
      {phone ? (
        <FoldPanel
          className="recorddetails-phone"
          label={t("record.details.title")}
          sections={rest}
        />
      ) : (
        <>
          {people.map((section) => (
            <DetailPanel key={section.key} section={section} />
          ))}
          <MoreDetails sections={tiers.more} />
        </>
      )}
    </div>
  );
}

function tiersOf(sections: readonly DetailSection[]): Tiers {
  const shown = sections.flatMap((section) => {
    const rows = (section.rows ?? []).filter((row) => !row.empty);
    const kept = { ...section, rows };
    return rows.length > 0 ||
      section.children ||
      section.quickAdd?.length ||
      section.empty
      ? [kept]
      : [];
  });
  const of = (tier: DetailTier) =>
    shown.filter((section) => (section.tier ?? "facts") === tier);
  let room = KEY_FACTS;
  const facts: DetailSection[] = [];
  const overflow: DetailSection[] = [];
  for (const section of of("facts")) {
    const rows = section.rows ?? [];
    const fits = rows.slice(0, room);
    room -= fits.length;
    if (fits.length > 0 || section.children || section.empty) {
      facts.push({ ...section, rows: fits });
    }
    if (rows.length > fits.length) {
      overflow.push({
        ...section,
        key: `${section.key}-more`,
        tier: "more",
        rows: rows.slice(fits.length),
        children: undefined,
      });
    }
  }
  return {
    facts,
    reach: of("reach"),
    people: of("people"),
    more: [...overflow, ...of("more")],
  };
}

function DetailPanel({ section }: Readonly<{ section: DetailSection }>) {
  return (
    <Panel
      flatHead
      className={`recorddetails-panel recorddetails-${section.tier ?? "facts"}`}
      title={section.label}
      help={section.help}
      titleAction={
        section.edit && <EditLink label={section.label} edit={section.edit} />
      }
    >
      <div className="recorddetails-body">
        <SectionBody section={section} />
      </div>
    </Panel>
  );
}

// Folded until the reader opens it, and kept as they left it on every record.
function MoreDetails({
  sections,
}: Readonly<{ sections: readonly DetailSection[] }>) {
  const t = useT();
  const [open, setOpen] = useState(
    () => readStored(STORAGE_KEYS.recordMoreDetailsOpen) === "1",
  );
  return (
    <FoldPanel
      className="recorddetails-more"
      label={t("record.details.more")}
      sections={sections}
      open={open}
      onToggle={(next) => {
        setOpen(next);
        writeStored(STORAGE_KEYS.recordMoreDetailsOpen, next ? "1" : "0");
      }}
    />
  );
}

// A panel whose head is its toggle. A lone section's Edit rides on that head;
// several sections each keep their own label and Edit inside.
function FoldPanel({
  className,
  label,
  sections,
  open,
  onToggle,
}: Readonly<{
  className: string;
  label: string;
  sections: readonly DetailSection[];
  open?: boolean;
  onToggle?: (open: boolean) => void;
}>) {
  if (sections.length === 0) {
    return null;
  }
  const [only] = sections;
  const lone = sections.length === 1 && only;
  return (
    <Panel className={`recorddetails-panel recorddetails-fold ${className}`}>
      <Disclosure
        summary={label}
        open={open}
        onToggle={onToggle}
        action={
          lone && lone.edit && <EditLink label={label} edit={lone.edit} />
        }
      >
        {lone ? (
          <SectionBody section={lone} />
        ) : (
          sections.map((section) => (
            <DetailGroup key={section.key} section={section} />
          ))
        )}
      </Disclosure>
    </Panel>
  );
}

function DetailGroup({ section }: Readonly<{ section: DetailSection }>) {
  const labelId = useId();
  return (
    <section className="recorddetails-group" aria-labelledby={labelId}>
      <div className="recorddetails-labelline">
        <Heading
          size="xxsmall"
          as="h2"
          id={labelId}
          className="recorddetails-label"
        >
          {section.label}
        </Heading>
        {section.help && <SectionHelp help={section.help} />}
        {section.edit && <EditLink label={section.label} edit={section.edit} />}
      </div>
      <SectionBody section={section} />
    </section>
  );
}

function SectionBody({ section }: Readonly<{ section: DetailSection }>) {
  const rows = section.rows ?? [];
  const bare = rows.length === 0 && !section.children;
  return (
    <>
      {rows.length > 0 &&
        (section.tier === "reach" ? (
          <ReachRows rows={rows} />
        ) : (
          <FactList grid facts={rows} />
        ))}
      {section.children}
      {bare && section.empty && (
        <p className="recorddetails-empty">{section.empty}</p>
      )}
      {section.quickAdd && section.quickAdd.length > 0 && (
        <div className="recorddetails-adds">
          {section.quickAdd.map((add) => (
            <Button
              key={add.key}
              variant="link"
              className="recorddetails-add"
              onClick={add.onAdd}
            >
              <Plus aria-hidden="true" />
              {add.label}
            </Button>
          ))}
        </div>
      )}
    </>
  );
}

// A row with a glyph names itself by the glyph; the term stays its name for a
// screen reader and its tip. A row without one reads as a fact.
function ReachRows({ rows }: Readonly<{ rows: readonly DetailRow[] }>) {
  const led = rows.filter((row) => row.icon);
  const plain = rows.filter((row) => !row.icon);
  return (
    <>
      {led.length > 0 && (
        <ul className="recorddetails-reachlist">
          {led.map((row) => (
            <li key={row.key} className="recorddetails-reachrow">
              <span
                className="recorddetails-reachicon"
                title={typeof row.term === "string" ? row.term : undefined}
                aria-hidden="true"
              >
                {row.icon}
              </span>
              <span className="sr-only">{row.term}: </span>
              <span className="recorddetails-reachvalue">
                <span className="recorddetails-reachline">{row.value}</span>
                {row.meta && (
                  <span className="recorddetails-reachmeta t-caption">
                    {row.meta}
                  </span>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
      {plain.length > 0 && <FactList grid facts={plain} />}
    </>
  );
}

function EditLink({
  label,
  edit,
}: Readonly<{ label: string; edit: Readonly<{ onEdit: () => void }> }>) {
  const t = useT();
  return (
    <Button
      variant="link"
      className="recorddetails-edit"
      aria-label={t("record.details.editSection", { section: label })}
      onClick={edit.onEdit}
    >
      {t("record.edit")}
    </Button>
  );
}

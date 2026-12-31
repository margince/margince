// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Children, type ReactNode, useId, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { formatNumber } from "../format/format";
import { useLocale, usePlural } from "../i18n";
import { AppLink } from "./applink";
import { Avatar } from "./avatar";
import type { AvatarKind } from "./avatarfallback";
import { Button } from "./button";
import { Heading } from "./heading";
import { CheckSquare, type LineIcon } from "./icons";
import { useTruncationTooltip, useTruncationTooltipAround } from "./tooltip";
import "./workrow.css";

/** The record a row is about, drawn as its `Avatar`. */
export type WorkMark = Readonly<{
  kind: AvatarKind;
  name: string;
  /** The record's own id, so its chip has one tone everywhere. */
  identity: string;
  logo?: string | null;
}>;

/** What kind of work or change a row is, drawn as its icon on the quiet tile. */
export type WorkKindMark = Readonly<{
  icon: LineIcon;
  /** `ai` is for what Margince suggests. */
  tone?: "danger" | "warning" | "ai";
  /** The kind in words for a screen reader, where the row does not say it. */
  label?: string;
}>;

/** When the work is due, or how long somebody has waited. */
export type WorkTime = Readonly<{
  /** The short form on the row: "4 d late", "14:00", "28 Dec". */
  text: string;
  /** The same in full, which a screen reader hears in its place. */
  spoken: string;
  late?: boolean;
  /** For a list that tells late work from work due today. */
  tone?: "danger" | "warning";
}>;

type WorkRowFace = Readonly<{
  /** Absent for work with no record, which draws a quiet tile; null draws none. */
  mark?: WorkMark | WorkKindMark | null;
  /** Words, or what draws them, such as a translated title; null where `children` hold it all. */
  title: ReactNode;
  /** One line under the title. Without it the title may take two lines. */
  detail?: ReactNode;
  /** A state that must be seen, such as a send that failed. */
  detailTone?: "warning";
  time?: WorkTime;
  /** The row is the one the pane beside the list shows. */
  current?: boolean;
  /** Written as `data-key`, for a list that moves focus between its rows. */
  rowKey?: string;
}>;

/** The whole row is one button, in a list beside its detail. */
type PressRow = Readonly<{
  onPress: () => void;
  href?: undefined;
  onOpen?: undefined;
  pick?: undefined;
  untimed?: undefined;
  actions?: undefined;
  glyphActions?: undefined;
  children?: undefined;
}>;

/** A row with controls of its own; its title is the way in, if it has one. */
type PlainRow = Readonly<{
  onPress?: undefined;
  /** The checkbox that selects the row. */
  pick?: ReactNode;
  /** Stands in the time's place on a row with no `time`, such as "Set date". */
  untimed?: ReactNode;
  actions?: ReactNode;
  /** `actions` are glyphs alone, so on a phone they stand under the time. */
  glyphActions?: boolean;
  /** Content that stays open under the row's words. */
  children?: ReactNode;
}> &
  (
    | Readonly<{ href?: string; onOpen?: undefined }>
    | Readonly<{ href?: undefined; onOpen: () => void }>
  );

export type WorkRowProps = WorkRowFace & (PressRow | PlainRow);

/** One piece of work in a list: who it is about, what to do, and when. */
export function WorkRow(props: WorkRowProps) {
  const { mark, title, detail, detailTone, time, current, rowKey } = props;
  const shared = {
    "data-key": rowKey,
    "data-bare": detail || title === null ? undefined : "",
    "aria-current": current ? ("true" as const) : undefined,
  };
  if (props.onPress) {
    return (
      <button
        type="button"
        className="work-row work-row-press"
        data-icons-still
        onClick={props.onPress}
        {...shared}
      >
        <WorkRowMark mark={mark} />{" "}
        <PressLine className="work-row-title" text={title} />{" "}
        {detail && (
          <PressLine
            className="work-row-detail"
            text={detail}
            tone={detailTone}
          />
        )}{" "}
        <WorkRowTime time={time} />
      </button>
    );
  }
  return (
    <div
      className="work-row work-row-plain"
      data-glyph-actions={props.glyphActions ? "" : undefined}
      {...shared}
    >
      {props.pick && <div className="work-row-pick">{props.pick}</div>}
      <WorkRowMark mark={mark} />
      {title !== null && (
        <PlainTitle title={title} href={props.href} onOpen={props.onOpen} />
      )}
      {detail && <PlainDetail text={detail} tone={detailTone} />}
      <WorkRowTime time={time} />
      {!time && props.untimed && (
        <span className="work-row-time">{props.untimed}</span>
      )}
      {props.children && <div className="work-row-open">{props.children}</div>}
      {props.actions && <div className="work-row-actions">{props.actions}</div>}
    </div>
  );
}

function WorkRowMark({ mark }: Pick<WorkRowFace, "mark">) {
  if (mark === null) return null;
  if (mark && "icon" in mark) {
    const { icon: Icon, tone, label } = mark;
    return (
      <span className="work-row-mark">
        <span className="work-row-tile" data-tone={tone} aria-hidden="true">
          <Icon />
        </span>
        {label && <span className="sr-only">{label}</span>}
      </span>
    );
  }
  return (
    <span className="work-row-mark" aria-hidden="true">
      {mark ? (
        <Avatar
          name={mark.name}
          identity={mark.identity}
          kind={mark.kind}
          src={mark.logo}
        />
      ) : (
        <span className="work-row-tile">
          <CheckSquare />
        </span>
      )}
    </span>
  );
}

function WorkRowTime({ time }: Readonly<{ time?: WorkTime }>) {
  if (!time) return null;
  return (
    <span
      className="work-row-time t-num"
      data-late={time.late ? "" : undefined}
      data-tone={time.tone}
    >
      <span aria-hidden="true">{time.text}</span>
      <span className="sr-only">{time.spoken}</span>
    </span>
  );
}

type LineProps = Readonly<{
  className: string;
  text: ReactNode;
  tone?: "warning";
}>;

// The tip repeats a plain string, and reads anything else off the row.
const plainText = (text: ReactNode) =>
  typeof text === "string" ? text : undefined;

// Inside a button the line takes no tab stop of its own: the pane beside the
// list shows the row that is picked in full.
function PressLine({ className, text, tone }: LineProps) {
  const { ref, trigger, tip } = useTruncationTooltipAround<HTMLSpanElement>(
    plainText(text),
  );
  return (
    <span ref={ref} className={className} data-tone={tone} {...trigger}>
      {text}
      {tip}
    </span>
  );
}

function PlainDetail({ text, tone }: Omit<LineProps, "className">) {
  const { ref, trigger, tip } = useTruncationTooltip<HTMLSpanElement>(
    plainText(text),
  );
  return (
    <span ref={ref} className="work-row-detail" data-tone={tone} {...trigger}>
      {text}
      {tip}
    </span>
  );
}

function PlainTitle({
  title,
  href,
  onOpen,
}: Readonly<{ title: ReactNode; href?: string; onOpen?: () => void }>) {
  const around = useTruncationTooltipAround<HTMLSpanElement>(plainText(title));
  const alone = useTruncationTooltip<HTMLSpanElement>(plainText(title));
  const { ref, trigger, tip } = href || onOpen ? around : alone;
  return (
    <span ref={ref} className="work-row-title" {...trigger}>
      {href && (
        <AppLink className="work-row-way" href={href}>
          {title}
        </AppLink>
      )}
      {onOpen && (
        <button type="button" className="work-row-way" onClick={onOpen}>
          {title}
        </button>
      )}
      {!href && !onOpen && title}
      {tip}
    </span>
  );
}

/** Past `limit` rows a group shows its first `shown`. */
export const WORK_GROUP_FOLD = { limit: 7, shown: 5 } as const;

/**
 * Rows of one kind of work under a heading, folded when there are many. Rows a
 * tab or a panel names already go without a heading.
 */
export function WorkGroup({
  heading,
  headingSize = "xxsmall",
  level = "h3",
  count,
  open = false,
  sticky = false,
  children,
}: Readonly<{
  heading?: string;
  /** `xsmall` for a page's own list, where the heading leads rows at body size. */
  headingSize?: "xsmall" | "xxsmall";
  level?: "h2" | "h3" | "h4";
  /** The figure beside the heading, where the rows drawn are not all of them. */
  count?: string;
  /** Opens a folded group, as when the selected row is in its folded part. It stays open. */
  open?: boolean;
  /** The heading stays at the top of the scrolling list. */
  sticky?: boolean;
  children: ReactNode;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const headingId = useId();
  const list = useRef<HTMLUListElement>(null);
  const [opened, setOpened] = useState(open);
  if (open && !opened) setOpened(true);
  const rows = Children.toArray(children);
  const folded = !opened && rows.length > WORK_GROUP_FOLD.limit;
  const drawn = folded ? rows.slice(0, WORK_GROUP_FOLD.shown) : rows;
  const rest = rows.length - drawn.length;
  const unfold = () => {
    flushSync(() => setOpened(true));
    // The pressed button is gone, so focus goes to the first row it revealed.
    list.current?.children[WORK_GROUP_FOLD.shown]
      ?.querySelector<HTMLElement>("button, a[href], input")
      ?.focus();
  };
  return (
    <section
      className="work-group"
      aria-labelledby={heading ? headingId : undefined}
    >
      {heading && (
        <div className="work-group-head" data-sticky={sticky ? "" : undefined}>
          <Heading size={headingSize} as={level} id={headingId}>
            {heading}
          </Heading>
          <span className="work-group-figure t-num">
            {count ?? formatNumber(rows.length, locale)}
          </span>
        </div>
      )}
      <ul ref={list} className="work-group-rows">
        {drawn.map((row, at) => (
          <li key={keyOf(row, at)}>{row}</li>
        ))}
      </ul>
      {folded && (
        <div className="work-group-more">
          <Button variant="link" onClick={unfold}>
            {plural("workRow.more", rest, {
              count: formatNumber(rest, locale),
            })}
          </Button>
        </div>
      )}
    </section>
  );
}

const keyOf = (row: ReturnType<typeof Children.toArray>[number], at: number) =>
  typeof row === "object" && "key" in row && row.key !== null ? row.key : at;

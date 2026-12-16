// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useCallback, useRef } from "react";
import type { HomeMark } from "../lib/homedealrow";
import { Eyebrow } from "./eyebrow";
import { Heading } from "./heading";
import { useMarker } from "./marker";
import { usePresence } from "./presence";
import { StateGlyph } from "./statedot";
import "./sheetstory.css";

export type SheetStorySize = "lead" | "secondary" | "brief";

/** A meta part never breaks after a numeral, so "14 Dec" and "3 days" hold. */
function bound(part: ReactNode): ReactNode {
  return typeof part === "string"
    ? part.replaceAll(/(\d\.?) (?=\p{L})/gu, "$1\xa0")
    : part;
}

const HEADLINE_ELEMENT = { 2: "h2", 3: "h3", 4: "h4" } as const;

type Parts = Readonly<{
  /** The state and the company, set in small caps after the state's mark. */
  kicker?: ReactNode;
  /** The word that marks a story changed since the reader last looked, such as "new". */
  news?: string;
  mark?: HomeMark;
  /** The record's name, as the button or link that opens it. */
  headline: ReactNode;
  level?: 2 | 3 | 4;
  /** The row's sentence. */
  deck?: ReactNode;
  /** Who and what it came from, and when. */
  byline?: ReactNode;
  /** When it is due and what it is worth. */
  dateline?: ReactNode;
  /** How late it is, in words, set in the danger ink after the dateline. */
  late?: ReactNode;
  /** The closing verb, such as "Open task →". */
  action?: ReactNode;
  /** The work is done: the story folds away and what stands under it moves up. */
  finished?: boolean;
}>;

/** A story on a front page; only the lead carries a body, opened by a drop cap. */
export function SheetStory(
  props: Parts &
    (
      | Readonly<{ size: "lead"; body?: ReactNode }>
      | Readonly<{ size: "secondary" | "brief"; body?: never }>
    ),
) {
  const { size, finished = false } = props;
  const root = useRef<HTMLElement>(null);
  const { mounted, state } = usePresence({ open: !finished, element: root });
  const marks = useMarker();
  const markRoot = marks.ref;
  const place = useCallback(
    (article: HTMLElement | null) => {
      root.current = article;
      markRoot(article);
    },
    [markRoot],
  );
  if (!mounted) return null;
  return (
    <article
      ref={place}
      className="sheet-story marker"
      data-size={size}
      data-state={state}
      inert={state === "closing"}
    >
      <div className="sheet-story-inner">
        <StoryText {...props} />
      </div>
      {marks.layers}
    </article>
  );
}

/** Byline, dateline and the late phrase share one line, the verb under it. */
function StoryMeta({
  byline,
  dateline,
  late,
  action,
}: Pick<Parts, "byline" | "dateline" | "late" | "action">) {
  const line = [byline, dateline, late].some((part) => part !== undefined);
  if (!line && action === undefined) return null;
  return (
    <div className="sheet-story-meta">
      {line && (
        <p className="sheet-story-line">
          {byline !== undefined && <span>{bound(byline)}</span>}
          {dateline !== undefined && <span>{bound(dateline)}</span>}
          {late !== undefined && (
            <span className="sheet-story-late">{late}</span>
          )}
        </p>
      )}
      {action !== undefined && (
        <div className="sheet-story-action">{action}</div>
      )}
    </div>
  );
}

function StoryText({
  size,
  kicker,
  news,
  mark,
  headline,
  level = 3,
  deck,
  body,
  ...meta
}: Parts & Readonly<{ size: SheetStorySize; body?: ReactNode }>) {
  return (
    <>
      {(kicker !== undefined || news !== undefined) && (
        <Eyebrow className="sheet-story-kicker">
          {mark !== undefined && <StateGlyph mark={mark} />}
          {kicker !== undefined && <span className="sheet-caps">{kicker}</span>}
          {news !== undefined && (
            <span className="sheet-caps sheet-story-news">{news}</span>
          )}
        </Eyebrow>
      )}
      <Heading
        size="medium"
        as={HEADLINE_ELEMENT[level]}
        className="sheet-story-headline"
      >
        {headline}
      </Heading>
      {deck !== undefined && <p className="sheet-story-deck">{deck}</p>}
      <StoryMeta {...meta} />
      {size === "lead" && body !== undefined && (
        <div className="sheet-story-body sheet-story-dropcap">
          {typeof body === "string" ? <p>{body}</p> : body}
        </div>
      )}
    </>
  );
}

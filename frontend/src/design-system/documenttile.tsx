// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { fileKind, useStoredFileClick } from "./filechip";
import "./documenttile.css";

/** A link to the file: a stored one carries `download`, a web address `target`. */
export type DocumentAnchor = Readonly<{
  href: string;
  download?: string;
  target?: string;
  rel?: string;
}>;

/**
 * One document as a tile in a gallery. A page-shaped stage is stamped with
 * its kind, then come its title, one line of facts and the caller's parts. The
 * title is the tile's door, stretched over the whole tile. Pressing the
 * paper opens it, and the caller's own verbs keep their presses.
 */
export function DocumentTile({
  filename,
  kind: namedKind,
  title,
  open,
  anchor,
  mark,
  meta,
  lapsed = false,
  layout = "tile",
  picture,
  body,
  children,
}: Readonly<{
  filename: string;
  /** The stage's kind when the filename has none to give, as a link's host. */
  kind?: string;
  title: string;
  /** Opens the document in a dialog over the page. */
  open?: () => void;
  /** Or links the file itself; a stored file previews where it can. */
  anchor?: DocumentAnchor;
  /** A badge in the stage's far corner, or at a row's end: the one fact worth seeing first. */
  mark?: ReactNode;
  /** One line of facts. Each wraps as a unit, so a date never splits. */
  meta?: readonly (string | null | undefined)[];
  /** A document no longer shared: its paper recedes. */
  lapsed?: boolean;
  /** A tile in a gallery, or a row in a list with the stage as its lead. */
  layout?: "tile" | "row";
  /** A picture's address: the stage shows the picture in place of a page. */
  picture?: string;
  /** Under the facts, inside the tile's body. */
  body?: ReactNode;
  /** Under the body, each section behind its own hairline. */
  children?: ReactNode;
}>) {
  const kind = namedKind ?? fileKind(filename);
  const row = layout === "row";
  const marked = mark ? <span className="board-doc-mark">{mark}</span> : null;
  return (
    <article
      className={[
        "board-doc",
        row ? "board-doc-row" : null,
        lapsed ? "board-doc-lapsed" : null,
      ]
        .filter(Boolean)
        .join(" ")}
      aria-label={title}
    >
      <div className="board-doc-stage">
        {picture ? (
          <img
            className="board-doc-picture"
            src={picture}
            alt=""
            loading="lazy"
          />
        ) : (
          // A shape, not a rendering: a document's bytes are never fetched to
          // draw a thumbnail, so the shape promises no page one.
          <span className="board-doc-page" aria-hidden>
            <span className="board-doc-page-line board-doc-page-head" />
            <span className="board-doc-page-line" />
            <span className="board-doc-page-line board-doc-page-short" />
            <span className="board-doc-page-line" />
            <span className="board-doc-page-line board-doc-page-short" />
          </span>
        )}
        {kind ? (
          <span className="board-doc-kind file-chip-kind" aria-hidden>
            {kind}
          </span>
        ) : null}
        {row ? null : marked}
      </div>
      <div className="board-doc-body">
        <DocumentDoor title={title} open={open} anchor={anchor} />
        <DocumentFacts facts={meta} />
        {body}
      </div>
      {/* A row's lead is too narrow to hold a badge beside a picture, so the
          badge ends the row instead. */}
      {row ? marked : null}
      {children}
    </article>
  );
}

function DocumentFacts({
  facts,
}: Readonly<{ facts?: readonly (string | null | undefined)[] }>) {
  const shown = (facts ?? []).filter((fact): fact is string => Boolean(fact));
  if (shown.length === 0) {
    return null;
  }
  // A fact may repeat (a category named like the file), so a key counts it.
  const seen = new Map<string, number>();
  const keyed = shown.map((fact) => {
    const occurrence = (seen.get(fact) ?? 0) + 1;
    seen.set(fact, occurrence);
    return { fact, key: `${fact}#${occurrence}` };
  });
  const lastKey = keyed.at(-1)?.key;
  return (
    <p className="t-caption board-doc-meta">
      {keyed.map(({ fact, key }) => (
        <span key={key} className="board-doc-fact">
          {key === lastKey ? fact : `${fact} · `}
        </span>
      ))}
    </p>
  );
}

// The title is the tile's door. It is a button for a dialog and a link for a
// file, or plain text when there is nothing to open.
function DocumentDoor({
  title,
  open,
  anchor,
}: Readonly<{ title: string; open?: () => void; anchor?: DocumentAnchor }>) {
  if (open) {
    return (
      <button
        type="button"
        className="board-doc-title board-doc-open"
        aria-haspopup="dialog"
        onClick={open}
      >
        {title}
      </button>
    );
  }
  if (anchor?.download) {
    return <StoredFileDoor title={title} anchor={anchor} />;
  }
  if (anchor) {
    return (
      <a className="board-doc-title board-doc-open" {...anchor}>
        {title}
      </a>
    );
  }
  return <p className="board-doc-title">{title}</p>;
}

function StoredFileDoor({
  title,
  anchor,
}: Readonly<{ title: string; anchor: DocumentAnchor }>) {
  const onClick = useStoredFileClick(anchor.href, anchor.download ?? "");
  return (
    <a
      className="board-doc-title board-doc-open"
      href={anchor.href}
      download={anchor.download}
      target={anchor.target}
      rel={anchor.rel}
      onClick={onClick}
    >
      {title}
    </a>
  );
}

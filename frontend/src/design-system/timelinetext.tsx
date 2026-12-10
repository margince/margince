import type { ReactNode } from "react";
import { useMemo, useState } from "react";
import { splitEmailBody } from "../format/emailtext";
import { useT } from "../i18n";
import { writtenAsMarkdown } from "./activitytimeline";
import { useLineClamped } from "./lineclamp";
import { NoteMarkdown } from "./markdown";
import { URL_PATTERN } from "./markdown-autolink";
import {
  ReaderRendering,
  type TranslatePress,
  TranslateToggle,
  usePressFocus,
} from "./readerrendering";
import "./composed.css";

import type { TimelineEntry } from "./timelineentry";
import "./timelinebody.css";

function linkify(text: string): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  for (const match of text.matchAll(URL_PATTERN)) {
    const at = match.index;
    if (at > last) {
      out.push(text.slice(last, at));
    }
    out.push(
      <a
        key={`${at}-${match[0]}`}
        href={match[0]}
        target="_blank"
        rel="noopener noreferrer nofollow"
        className="tl-text-link"
      >
        {match[0]}
      </a>,
    );
    last = at + match[0].length;
  }
  if (last < text.length) {
    out.push(text.slice(last));
  }
  return out;
}

/**
 * TimelineText is the message itself, three lines by default and the whole of
 * it on request. A timeline of full emails would be a mailbox.
 *
 * On a mail row the sign-off and quoted history fold into a second control,
 * because the split is a heuristic and may take too much. Only a mail is split,
 * since a note may say "Viele Grüße" as prose. What a rep writes (a note, call,
 * meeting or task) is markdown; a mail, a chat and a transcript stay text.
 */
export function TimelineText({
  text,
  entry,
  press,
  renderedSubject,
}: Readonly<{
  text: string;
  entry: Pick<TimelineEntry, "kind" | "transcript" | "subject">;
  press?: TranslatePress | null;
  /** The subject in the reader's language, while a rendering is shown. */
  renderedSubject?: string;
}>) {
  const t = useT();
  const email = entry.kind === "email";
  const [open, setOpen] = useState(false);
  const [tailOpen, setTailOpen] = useState(false);
  // Markdown is block content, which a <span> may not hold.
  const Block = writtenAsMarkdown(entry) ? "div" : "span";
  // The tail is what the reader is spared. `trimmed` is what the row shows and
  // what the clamp measures, so the split must happen before that effect.
  const parts = useMemo(
    () => (email ? splitEmailBody(text, entry.subject ?? "") : null),
    [email, text, entry.subject],
  );
  const trimmed = parts
    ? [parts.header, parts.main].filter(Boolean).join("\n\n")
    : text.trim();
  const tail = parts?.trimmed ?? "";
  // A row is keyed by activity id, so this stays mounted when its entry is
  // replaced. The next mail's signature stays closed.
  const [shownFor, setShownFor] = useState(text);
  if (shownFor !== text) {
    setShownFor(text);
    setTailOpen(false);
  }

  // The clamp is three visual lines at the column's width.
  const [setEl, clipped] = useLineClamped(open, trimmed);
  const pressFocus = usePressFocus();

  if (!trimmed) {
    return null;
  }
  const folded = clipped && !open;
  const more = (
    <button
      type="button"
      className="tl-text-toggle"
      aria-expanded={open}
      onClick={() => setOpen(!open)}
    >
      {open ? t("timeline.textLess") : t("timeline.textMore")}
    </button>
  );
  return (
    <Block className="tl-text" {...pressFocus}>
      <RenderedSubject subject={renderedSubject} original={entry.subject} />
      <Block ref={setEl} className={open ? "tl-text-full" : "tl-text-clamp"}>
        <ClampedWords
          markdown={Block === "div"}
          text={trimmed}
          press={press}
          folded={folded}
        />
      </Block>
      {/* One row whenever a press rides it, so Show more keeps its element, and
          its focus, as the text folds and opens. */}
      {(clipped || open) &&
        (press ? (
          <span className="tl-text-toggle-row">
            {more}
            {folded && (
              <>
                <span aria-hidden="true">·</span>
                <TranslateToggle
                  {...press}
                  placement="line"
                  className="tl-text-toggle"
                />
              </>
            )}
          </span>
        ) : (
          more
        ))}
      {/* Offered whenever something was folded away, not only once the message
          is expanded: a mail short enough never to clip still has a signature,
          and gating this on the clamp would put that text out of reach. */}
      {tail && (
        <>
          <button
            type="button"
            className="tl-text-toggle tl-text-tail-toggle"
            aria-expanded={tailOpen}
            onClick={() => setTailOpen(!tailOpen)}
          >
            {tailOpen ? t("timeline.tailLess") : t("timeline.tailMore")}
          </button>
          {tailOpen && <span className="tl-text-tail">{linkify(tail)}</span>}
        </>
      )}
    </Block>
  );
}

/** The subject in the reader's language, when it says something the title does not. */
function RenderedSubject({
  subject,
  original,
}: Readonly<{ subject?: string; original?: string | null }>) {
  return subject && subject !== original ? (
    <span className="readerrendering__subject">{subject}</span>
  ) : null;
}

/**
 * The words under the clamp, with the press after the last one. A clamp cuts
 * inline content, so a folded text carries its press on the Show more line.
 * This one stays, inert, so the clamp measures the same folded or not.
 */
function ClampedWords({
  markdown,
  text,
  press,
  folded,
}: Readonly<{
  markdown: boolean;
  text: string;
  press?: TranslatePress | null;
  folded: boolean;
}>) {
  const inline = press && (
    <span inert={folded} aria-hidden={folded || undefined}>
      <TranslateToggle {...press} />
    </span>
  );
  return markdown ? (
    <div className={inline ? "readerrendering__flow" : undefined}>
      <NoteMarkdown source={text} />
      {inline}
    </div>
  ) : (
    <>
      {linkify(text)}
      {inline}
    </>
  );
}

/** The kinds a member writes words into, which the reader may ask to see in their language. */
const RENDERED_KINDS: ReadonlySet<TimelineEntry["kind"]> = new Set([
  "email",
  "note",
  "meeting",
  "call",
  "task",
]);

/**
 * A row's text with the press that shows it in the reader's own language, for
 * the kinds a member writes words into. Every other row draws TimelineText alone.
 */
export function TimelineBody({
  body,
  entry,
}: Readonly<{
  body: string;
  entry: Pick<
    TimelineEntry,
    "id" | "kind" | "transcript" | "language" | "sourceVersion" | "subject"
  >;
}>) {
  if (!RENDERED_KINDS.has(entry.kind)) {
    return <TimelineText text={body} entry={entry} />;
  }
  return (
    <ReaderRendering
      key={`${entry.id}:${entry.sourceVersion}`}
      activityId={entry.id}
      sourceVersion={entry.sourceVersion}
      language={entry.language}
    >
      {(view) => (
        <TimelineText
          text={view.body ?? body}
          entry={entry}
          press={view.press}
          renderedSubject={view.subject}
        />
      )}
    </ReaderRendering>
  );
}

/** Internal notes stay separate from the calendar description in every timeline. */
export function MeetingNotesText({ notes }: Readonly<{ notes: string }>) {
  const t = useT();
  return (
    <section>
      <p className="t-caption">{t("meeting.internalNotes")}</p>
      <NoteMarkdown source={notes} />
    </section>
  );
}

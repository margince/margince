// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AriaAttributes, ReactNode } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { SparksMark } from "./sparksmark";
import "./voice.css";

export type VoiceElement = "p" | "span" | "div" | "li" | "h2" | "h3" | "h4";

// What the words are to the reader, named on the speaker line. A new kind is one
// member here and one label key in each catalog.
export type VoiceKind = "suggestion" | "summary" | "insight" | "update";

const KIND_LABEL = {
  suggestion: "voiceKind.suggestion",
  summary: "voiceKind.summary",
  insight: "voiceKind.insight",
  update: "voiceKind.update",
} as const satisfies Record<VoiceKind, MessageKey>;

export type VoiceTone = "accent" | "ai";

type Said = AriaAttributes & {
  children?: ReactNode;
  tone?: VoiceTone;
  id?: string;
  "data-testid"?: string;
};

type Bubble = Said & {
  as?: VoiceElement;
  kind: VoiceKind;
  // The bubble carries on a message an earlier bubble began, so the speaker
  // is named once, on the first.
  follows?: boolean;
  quiet?: boolean;
  // The bubble fills its holder's inline size instead of fitting its words.
  wide?: boolean;
  inline?: false;
};

// Words inside a line of other words or controls: the mark leads them in the
// line's own size and colour, with no bubble and no speaker line.
type Inline = Said & {
  inline: true;
  as?: never;
  follows?: never;
  quiet?: never;
  wide?: never;
  kind?: never;
};

export type VoiceProps = Readonly<Bubble | Inline>;

// A paragraph or block of its own is a note, and its speaker is read. Inside a
// heading, a list item or a line, no role, so the words alone name what holds them.
const NOTE: ReadonlySet<VoiceElement> = new Set(["p", "div"]);

/**
 * Words Margince wrote, or worked over with the connected AI, in a bubble whose
 * speaker line names what they are. The look changes through these props only.
 */
export function Voice({
  children,
  as: Element = "p",
  follows = false,
  quiet = false,
  inline = false,
  wide = false,
  kind,
  tone = "accent",
  ...semantics
}: VoiceProps) {
  const t = useT();
  if (inline) {
    return (
      <span
        className="voice"
        data-voice=""
        data-inline=""
        data-tone={tone}
        {...semantics}
      >
        <span className="voice-words">{children}</span>
      </span>
    );
  }
  const note = NOTE.has(Element);
  const label = kind && t(KIND_LABEL[kind]);
  return (
    <Element
      className="voice"
      data-voice=""
      data-follows={follows || undefined}
      data-quiet={quiet || undefined}
      data-wide={wide || undefined}
      data-tone={tone}
      role={note ? "note" : undefined}
      {...semantics}
    >
      <span className="voice-bubble">
        {!follows && !quiet && (
          <span className="voice-name" aria-hidden={note ? undefined : "true"}>
            <SparksMark className="voice-mark" />
            {label}
          </span>
        )}
        {quiet && !follows && note && <span className="sr-only">{label}</span>}
        <span className="voice-words">{children}</span>
      </span>
    </Element>
  );
}

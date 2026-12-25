// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AriaAttributes, ReactNode } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { Badge } from "./atoms";
import { SparksMark } from "./sparksmark";
import "./voice.css";
import { wholeEnd } from "./voiceend";

type VoiceElement = "p" | "span" | "div" | "li" | "h2" | "h3" | "h4";

// What the words are to the reader, named on the chip before them. A new kind is one
// member here and one label key in each catalog.
export type VoiceKind = "suggestion" | "summary" | "insight" | "update";

const KIND_LABEL = {
  suggestion: "voiceKind.suggestion",
  summary: "voiceKind.summary",
  insight: "voiceKind.insight",
  update: "voiceKind.update",
} as const satisfies Record<VoiceKind, MessageKey>;

type Said = AriaAttributes & {
  children?: ReactNode;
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

// Words inside a line, a row, a link or a control: a small bubble of its own,
// the mark before the words and no chip.
type Inline = Said & {
  inline: true;
  as?: never;
  follows?: never;
  quiet?: never;
  wide?: never;
  kind?: never;
};

type VoiceProps = Readonly<Bubble | Inline>;

// A paragraph or block of its own is a note, and its speaker is read. Inside a
// heading, a list item or a line, no role, so the words alone name what holds them.
const NOTE: ReadonlySet<VoiceElement> = new Set(["p", "div"]);

/**
 * Words Margince wrote, or worked over with the connected AI, in a bubble whose
 * chip names what they are. The look changes through these props only.
 */
export function Voice({
  children,
  as: Element = "p",
  follows = false,
  quiet = false,
  inline = false,
  wide = false,
  kind,
  ...semantics
}: VoiceProps) {
  const t = useT();
  const words = (
    <span className="voice-words">
      {typeof children === "string" ? wholeEnd(children) : children}
    </span>
  );
  if (inline) {
    return (
      <span className="voice" data-voice="" data-inline="" {...semantics}>
        <span className="voice-bubble">
          <SparksMark className="voice-mark" />
          {words}
        </span>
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
      role={note ? "note" : undefined}
      {...semantics}
    >
      <span className="voice-bubble">
        {!follows && !quiet && (
          <span className="voice-name" aria-hidden={note ? undefined : "true"}>
            <Badge job="category" tone="ai">
              {label}
            </Badge>
          </span>
        )}
        {quiet && !follows && note && <span className="sr-only">{label}</span>}
        {!follows && " "}
        {words}
      </span>
    </Element>
  );
}

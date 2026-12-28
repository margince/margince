// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type AriaAttributes, type ReactNode, useContext } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { Badge } from "./atoms";
import { SparksMark } from "./sparksmark";
import "./voice.css";
import { InVoice, OnPaper, VoiceWords } from "./voiceend";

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
  inline?: false;
};

// Words inside a line, a row, a link or a control: a small bubble of its own,
// the mark before the words and no chip.
type Inline = Said & {
  inline: true;
  as?: never;
  follows?: never;
  quiet?: never;
  kind?: never;
};

type VoiceProps = Readonly<Bubble | Inline>;

// A paragraph or block of its own is a note, and its speaker is read. Inside a
// heading, a list item or a line, no role, so the words alone name what holds them.
const NOTE: ReadonlySet<VoiceElement> = new Set(["p", "div"]);

/**
 * A page set as a newspaper. Every `Voice` on it is print: the serif in the
 * page's own ink, with no bubble, chip or mark. The page says once, in its own
 * words, that Margince wrote them. A dialog resets it, so one that belongs to
 * the paper wraps its own content again.
 */
export function VoicePaper({ children }: Readonly<{ children: ReactNode }>) {
  return <OnPaper value={true}>{children}</OnPaper>;
}

/**
 * Words Margince wrote, or worked over with the connected AI, in a bubble whose
 * chip names what they are. The look changes through these props, and through
 * the `VoicePaper` it stands on.
 */
export function Voice({
  children,
  as: Element = "p",
  follows = false,
  quiet = false,
  inline = false,
  kind,
  ...semantics
}: VoiceProps) {
  const t = useT();
  const paper = useContext(OnPaper);
  const words = (
    <span className="voice-words">
      <InVoice value={true}>
        <VoiceWords>{children}</VoiceWords>
      </InVoice>
    </span>
  );
  if (inline) {
    return (
      <span
        className="voice"
        data-voice=""
        data-inline=""
        data-paper={paper || undefined}
        {...semantics}
      >
        <span className="voice-bubble">
          {!paper && <SparksMark className="voice-mark" />}
          {words}
        </span>
      </span>
    );
  }
  const note = NOTE.has(Element);
  const label = kind && t(KIND_LABEL[kind]);
  const chip = !follows && !quiet && !paper;
  return (
    <Element
      className="voice"
      data-voice=""
      data-follows={follows || undefined}
      data-quiet={quiet || undefined}
      data-paper={paper || undefined}
      role={note ? "note" : undefined}
      {...semantics}
    >
      <span className="voice-bubble">
        {chip && (
          <span className="voice-name" aria-hidden={note ? undefined : "true"}>
            <Badge job="category" tone="ai">
              {label}
            </Badge>
          </span>
        )}
        {!chip && !follows && note && <span className="sr-only">{label}</span>}
        {!follows && " "}
        {words}
      </span>
    </Element>
  );
}

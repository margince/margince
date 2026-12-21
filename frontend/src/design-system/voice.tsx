// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AriaAttributes, ReactNode } from "react";
import { useT } from "../i18n";
import { SparksMark } from "./sparksmark";
import "./voice.css";

export type VoiceElement = "p" | "span" | "div" | "li" | "h2" | "h3" | "h4";

type Said = AriaAttributes & {
  children?: ReactNode;
  id?: string;
  "data-testid"?: string;
};

type Bubble = Said & {
  as?: VoiceElement;
  // The bubble carries on a message an earlier bubble began, so the speaker
  // is named once, on the first.
  follows?: boolean;
  quiet?: boolean;
  inline?: false;
};

// Words inside a line of other words or controls: the mark leads them in the
// line's own size and colour, with no bubble and no speaker line.
type Inline = Said & {
  inline: true;
  as?: never;
  follows?: never;
  quiet?: never;
};

export type VoiceProps = Readonly<Bubble | Inline>;

// A paragraph or block of its own is a note, and its speaker is read. Inside a
// heading, a list item or a line, no role, so the words alone name what holds them.
const NOTE: ReadonlySet<VoiceElement> = new Set(["p", "div"]);

/**
 * Words Margince wrote, or worked over with the connected AI, in a bubble that
 * names Margince as their speaker. The look changes through these props only.
 */
export function Voice({
  children,
  as: Element = "p",
  follows = false,
  quiet = false,
  inline = false,
  ...semantics
}: VoiceProps) {
  const t = useT();
  if (inline) {
    return (
      <span className="voice" data-voice="" data-inline="" {...semantics}>
        <span className="voice-words">{children}</span>
      </span>
    );
  }
  const note = NOTE.has(Element);
  const speaker = t("ob.ai.speakerName");
  return (
    <Element
      className="voice"
      data-voice=""
      data-follows={follows || undefined}
      data-quiet={quiet || undefined}
      role={note ? "note" : undefined}
      {...semantics}
    >
      <span className="voice-bubble">
        {!follows && !quiet && (
          <span className="voice-name" aria-hidden={note ? undefined : "true"}>
            <SparksMark className="voice-mark" />
            {speaker}
          </span>
        )}
        {quiet && !follows && note && (
          <span className="sr-only">{speaker}</span>
        )}
        <span className="voice-words">{children}</span>
      </span>
    </Element>
  );
}

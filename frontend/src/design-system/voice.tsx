// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AriaAttributes, ReactNode } from "react";
import { useT } from "../i18n";
import { VerifiedFilled } from "./materialsymbols";
import "./voice.css";

export type VoiceElement = "p" | "span" | "div" | "li" | "h2" | "h3" | "h4";

export type VoiceProps = Readonly<
  AriaAttributes & {
    children?: ReactNode;
    as?: VoiceElement;
    // The bubble carries on a message an earlier bubble began, so the speaker
    // is named once, on the first.
    follows?: boolean;
    id?: string;
    "data-testid"?: string;
  }
>;

/**
 * Words Margince wrote, or worked over with the connected AI, in a bubble that
 * names Margince as their speaker. The look changes through these props only.
 */
export function Voice({
  children,
  as: Element = "p",
  follows = false,
  ...semantics
}: VoiceProps) {
  const t = useT();
  return (
    <Element
      className="voice"
      data-voice=""
      data-follows={follows || undefined}
      {...semantics}
    >
      <span className="voice-bubble">
        {/* Hidden from the accessible name, so a heading or a link that holds a
            voice is still named by its words alone. */}
        {!follows && (
          <span className="voice-name" aria-hidden="true">
            <VerifiedFilled />
            {t("ob.ai.speakerName")}
          </span>
        )}
        <span className="voice-words">{children}</span>
      </span>
    </Element>
  );
}

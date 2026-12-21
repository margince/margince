// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AriaAttributes, ReactNode } from "react";
import { Logomark } from "./logomark";
import "./voice.css";

export const VOICE_SIZES = [
  "body",
  "lead",
  "greeting",
  "task",
  "story",
  "headline",
  "row",
] as const;

export type VoiceSize = (typeof VOICE_SIZES)[number];

export type VoiceElement = "p" | "span" | "div" | "li" | "h2" | "h3" | "h4";

export type VoiceProps = Readonly<
  AriaAttributes & {
    children?: ReactNode;
    size?: VoiceSize;
    as?: VoiceElement;
    // Another bubble of the same message follows: the mark and the tail go to
    // the last one, and this one keeps the mark's room so the run lines up.
    continues?: boolean;
    id?: string;
    "data-testid"?: string;
  }
>;

/**
 * Words Margince wrote, or worked over with the connected AI, said by its mark
 * in a bubble. The look changes through these props only.
 */
export function Voice({
  children,
  size = "body",
  as: Element = "p",
  continues = false,
  ...semantics
}: VoiceProps) {
  return (
    <Element
      className="voice"
      data-voice={size}
      data-continues={continues || undefined}
      {...semantics}
    >
      <span className="voice-avatar" aria-hidden="true">
        <Logomark />
      </span>
      <span className="voice-bubble">{children}</span>
    </Element>
  );
}

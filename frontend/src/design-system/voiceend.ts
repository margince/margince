// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";

const SHORT_END = 10;
// More than this kept together would widen a narrow column or split a word.
const LONGEST_END = 18;

/** The words with a short last one tied by a no-break space to what stands
 *  before it, so the last line never holds a stub. */
export function wholeEnd(words: string): string {
  const before = words.split(" ");
  let end = before.pop() ?? "";
  for (
    let word = before.at(-1);
    word !== undefined &&
    end.length <= SHORT_END &&
    word.length + 1 + end.length <= LONGEST_END;
    word = before.at(-1)
  ) {
    before.pop();
    end = `${word}\u00a0${end}`;
  }
  return [...before, end].join(" ");
}

/** Whether the words stand in a `Voice`, which sets it. */
export const InVoice = createContext(false);

/** The words as they are, with `wholeEnd` applied to a string in a `Voice`. */
export function VoiceWords({
  children,
}: Readonly<{ children?: ReactNode }>): ReactNode {
  const spoken = useContext(InVoice);
  return spoken && typeof children === "string" ? wholeEnd(children) : children;
}

/** Whether a `Voice` stands on the paper, where it is print and no bubble. */
export const OnPaper = createContext(false);

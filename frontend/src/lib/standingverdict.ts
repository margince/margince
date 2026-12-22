// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { FocusWriter } from "../design-system/focuscard";
import type { ReadingTone } from "../design-system/readingtone";

/**
 * Who wrote a record's call. `records` is a rule over the CRM's own rows;
 * `model` is a sentence a model wrote from `count` of them, the only one a
 * Focus card labels.
 */
export type StandingSources =
  | Readonly<{ by: "records" }>
  | Readonly<{ by: "model"; count: number }>;

/** A record's call: one word, the sentence that says why, and the tone both
 *  are drawn in. A `note` is what a rep wrote about it. */
export type StandingVerdict = Readonly<{
  word: string;
  sentence?: ReactNode;
  note?: string;
  tone: ReadingTone;
  // Who wrote the sentence.
  writtenBy: FocusWriter;
}>;

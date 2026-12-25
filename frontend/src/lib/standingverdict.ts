// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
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
  // The sentence is not Margince's reading but a quote, a recorded fact, an
  // absence or a fault, so the card sets it as plain text.
  typed?: boolean;
  note?: string;
  tone: ReadingTone;
}>;

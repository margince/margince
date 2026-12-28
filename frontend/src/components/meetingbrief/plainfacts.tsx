// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the record says, as plain text: no bubble, because Margince only
// repeats it here. The bubble stays with what it advises.

import type { ComponentProps } from "react";
import type { components } from "../../api/schema";
import { type CitationMode, Citations, firstCitations } from "../citations";
import "./plainfacts.css";

type BriefSentence = components["schemas"]["CompanyBriefSentence"];

type Opens = Omit<ComponentProps<typeof Citations>, "evidence">;

/** One recorded sentence with its sources under it. */
export function PlainFact({
  sentence,
  ...opens
}: Opens & Readonly<{ sentence: BriefSentence }>) {
  return (
    <div>
      <p className="mb-fact t-body">{sentence.text}</p>
      <div className="t-caption">
        <Citations evidence={sentence.evidence} {...opens} />
      </div>
    </div>
  );
}

/**
 * A section's sentences, each source drawn once, at the first line citing it.
 * `collected` draws them all under the last line, for one description of a record.
 */
export function PlainFacts({
  sentences,
  citations = "per-sentence",
  ...opens
}: Opens &
  Readonly<{
    sentences: readonly BriefSentence[];
    citations?: CitationMode;
  }>) {
  const cites = firstCitations(sentences.map((sentence) => sentence.evidence));
  return (
    <ul className="mb-facts">
      {sentences.map((sentence, index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the list is replaced wholesale on every read, never reordered in place
        <li key={index}>
          <PlainFact
            sentence={{
              ...sentence,
              evidence:
                citations === "per-sentence" ? (cites[index] ?? []) : [],
            }}
            {...opens}
          />
        </li>
      ))}
      {citations === "collected" && (
        <li className="t-caption">
          <Citations
            evidence={sentences.flatMap((sentence) => sentence.evidence)}
            {...opens}
          />
        </li>
      )}
    </ul>
  );
}

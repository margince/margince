// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the record says, as plain text: no bubble, because Margince only
// restates it here. The bubble stays with what it advises.

import type { ComponentProps } from "react";
import type { components } from "../../api/schema";
import { Citations, firstCitations } from "../citations";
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
  sources = true,
  ...opens
}: Opens &
  Readonly<{
    sentences: readonly BriefSentence[];
    sources?: boolean | "collected";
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
              evidence: sources === true ? (cites[index] ?? []) : [],
            }}
            {...opens}
          />
        </li>
      ))}
      {sources === "collected" && (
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

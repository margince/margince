// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the record says, as plain text: no bubble, because Margince only
// restates it here. The bubble stays with what it advises.

import type { components } from "../../api/schema";
import { Citations, firstCitations } from "../citations";

type BriefSentence = components["schemas"]["CompanyBriefSentence"];

type Opens = Readonly<{
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenEmail?: (activityId: string) => void;
}>;

/** One recorded sentence with its sources under it. */
export function PlainFact({
  sentence,
  onOpenRecord,
  onOpenEmail,
}: Opens & Readonly<{ sentence: BriefSentence }>) {
  return (
    <div>
      <p className="mb-fact t-body">{sentence.text}</p>
      <div className="t-caption">
        <Citations
          evidence={sentence.evidence}
          onOpenRecord={onOpenRecord}
          onOpenEmail={onOpenEmail}
        />
      </div>
    </div>
  );
}

/** A section's sentences, each source drawn once, at the first line citing it. */
export function PlainFacts({
  sentences,
  sources = true,
  ...opens
}: Opens &
  Readonly<{ sentences: readonly BriefSentence[]; sources?: boolean }>) {
  const cites = firstCitations(sentences.map((sentence) => sentence.evidence));
  return (
    <ul className="mb-facts">
      {sentences.map((sentence, index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the list is replaced wholesale on every read, never reordered in place
        <li key={index}>
          <PlainFact
            sentence={{
              ...sentence,
              evidence: sources ? (cites[index] ?? []) : [],
            }}
            {...opens}
          />
        </li>
      ))}
    </ul>
  );
}

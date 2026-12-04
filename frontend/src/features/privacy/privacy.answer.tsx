// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { Button, Field, Textarea } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { type Translator, useT } from "../../i18n";
import { type DsrClosing, ERASURE_ANSWER_LABEL } from "../../lib/privacy.logic";

type DataSubjectRequest = components["schemas"]["DataSubjectRequest"];

// The answer someone recorded, or null when the erasure that retired the
// case left its placeholder in its place.
export function writtenAnswer(dsr: DataSubjectRequest): string | null {
  return dsr.resolution_removed ? null : (dsr.resolution ?? null);
}

// A fulfilled erasure's answer is a fixed word, shown in the reader's language.
// Only that erasure writes those words; on any other request they are the officer's own.
export function answerText(dsr: DataSubjectRequest, t: Translator): string {
  const written = writtenAnswer(dsr);
  if (written === null) return t("privacy.answerRemoved");
  const fixed =
    dsr.kind === "erasure" && dsr.status === "fulfilled"
      ? ERASURE_ANSWER_LABEL[written]
      : undefined;
  return fixed ? t(fixed) : written;
}

export type ClosingDraft = Readonly<{
  closing: DsrClosing;
  edit: (change: Partial<DsrClosing>) => void;
  // A colleague saved a new answer while the draft says something else. The
  // officer picks one before the next write sends either.
  savedMeanwhile: boolean;
  takeSaved: () => void;
  keepDraft: () => void;
  // The answer this drawer is about to save. Its own save coming back is no
  // colleague's answer, even when the officer typed on meanwhile.
  sending: (resolution: string) => void;
  // The save of this answer is known not to have landed: refused for good, or
  // never sent. Only the marker that save set is cleared.
  refused: (resolution: string) => void;
}>;

// The answer box rests on the answer the server holds and on whether the subject
// is erased. A retired subject drops the draft answer and the requester's
// address, since either may name who asked. A colleague's new answer replaces
// only a draft nobody typed into; a typed draft stays, and the officer picks.
export function useClosingDraft(dsr: DataSubjectRequest): ClosingDraft {
  const held = writtenAnswer(dsr) ?? "";
  const erased = Boolean(dsr.subject_erased);
  const [closing, setClosing] = useState<DsrClosing>(() => requestClosing(dsr));
  const [basis, setBasis] = useState({ held, erased });
  const [unchosen, setUnchosen] = useState(false);
  // How many saves of each answer this drawer sent and has not seen settle. Two
  // saves of one answer each hold a mark, so refusing the second keeps the first.
  const [sent, setSent] = useState<ReadonlyMap<string, number>>(new Map());
  if (basis.held !== held || basis.erased !== erased) {
    setBasis({ held, erased });
    const own = (sent.get(held.trim()) ?? 0) > 0;
    if (own) setSent((current) => withCount(current, held.trim(), 0));
    const typed = closing.resolution.trim();
    if (basis.erased !== erased) {
      setClosing((current) => ({
        ...current,
        resolution: held,
        requesterEmail: "",
      }));
      setUnchosen(false);
    } else if (typed === basis.held.trim()) {
      setClosing((current) => ({ ...current, resolution: held }));
      setUnchosen(false);
    } else {
      setUnchosen(!own && typed !== held.trim());
    }
  }
  return {
    closing,
    edit: (change) => setClosing((current) => ({ ...current, ...change })),
    savedMeanwhile: unchosen && closing.resolution.trim() !== held.trim(),
    takeSaved: () => {
      setClosing((current) => ({ ...current, resolution: held }));
      setUnchosen(false);
    },
    keepDraft: () => setUnchosen(false),
    sending: (resolution) => {
      // Only an answer the save carries, and that changes the held one, is ours.
      const text = resolution.trim();
      if (text !== "" && text !== held.trim()) {
        setSent((current) =>
          withCount(current, text, (current.get(text) ?? 0) + 1),
        );
      }
    },
    refused: (resolution) => {
      const text = resolution.trim();
      setSent((current) =>
        withCount(current, text, (current.get(text) ?? 0) - 1),
      );
    },
  };
}

// withCount is marks with text held count times; at zero or below it drops
// text. A Map, so an answer such as "constructor" is a key like any other.
function withCount(
  marks: ReadonlyMap<string, number>,
  text: string,
  count: number,
): ReadonlyMap<string, number> {
  const next = new Map(marks);
  if (count > 0) next.set(text, count);
  else next.delete(text);
  return next;
}

function requestClosing(dsr: DataSubjectRequest): DsrClosing {
  return {
    resolution: writtenAnswer(dsr) ?? "",
    identityCheck: dsr.identity_verified ? "confirm_link" : "",
    requesterEmail: "",
  };
}

// The answer box, and the choice it offers when a colleague saved another
// answer while this one was being typed.
export function DsrAnswer({
  dsr,
  answer,
  onDraft,
}: Readonly<{
  dsr: DataSubjectRequest;
  answer: ClosingDraft;
  onDraft: (change: Partial<DsrClosing>) => void;
}>) {
  const t = useT();
  return (
    <>
      <Field
        label={t("privacy.resolution")}
        hint={t(
          dsr.kind === "erasure"
            ? "privacy.resolutionErasureHint"
            : "privacy.resolutionRequired",
        )}
      >
        {(control) => (
          <Textarea
            {...control}
            value={answer.closing.resolution}
            onChange={(event) => onDraft({ resolution: event.target.value })}
          />
        )}
      </Field>
      {answer.savedMeanwhile && (
        <Callout
          kind="event"
          tone="warning"
          title={t("privacy.answerSavedMeanwhile")}
          actions={
            <>
              <Button onClick={answer.takeSaved}>
                {t("privacy.answerUseSaved")}
              </Button>
              <Button variant="ghost" onClick={answer.keepDraft}>
                {t("privacy.answerKeepMine")}
              </Button>
            </>
          }
        >
          <p className="privacy-wrap">{answerText(dsr, t)}</p>
          <p>{t("privacy.answerSavedMeanwhileHelp")}</p>
        </Callout>
      )}
    </>
  );
}

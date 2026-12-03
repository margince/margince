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

// An erasure's answer is a fixed word, shown in the reader's language. Only the
// erasure writes those words, so on any other request they are the officer's own.
export function answerText(dsr: DataSubjectRequest, t: Translator): string {
  const written = writtenAnswer(dsr);
  if (written === null) return t("privacy.answerRemoved");
  const fixed =
    dsr.kind === "erasure" ? ERASURE_ANSWER_LABEL[written] : undefined;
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
}>;

// The answer box rests on the answer the server holds and on whether the subject
// is erased. A retired subject drops the draft, since it may name who asked. A
// colleague's new answer replaces only a draft nobody typed into; a typed draft
// stays, and the officer picks between the two.
export function useClosingDraft(dsr: DataSubjectRequest): ClosingDraft {
  const held = writtenAnswer(dsr) ?? "";
  const erased = Boolean(dsr.subject_erased);
  const [closing, setClosing] = useState<DsrClosing>(() => requestClosing(dsr));
  const [basis, setBasis] = useState({ held, erased });
  const [unchosen, setUnchosen] = useState(false);
  if (basis.held !== held || basis.erased !== erased) {
    setBasis({ held, erased });
    const typed = closing.resolution.trim();
    if (basis.erased !== erased || typed === basis.held.trim()) {
      setClosing((current) => ({ ...current, resolution: held }));
      setUnchosen(false);
    } else {
      setUnchosen(typed !== held.trim());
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
  };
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

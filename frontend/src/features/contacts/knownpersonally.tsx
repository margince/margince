// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { Field, Textarea } from "../../design-system/field";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { blankRequired, problemMessageOf, unwrap } from "../../lib/problem";

type QualifyingEvent = components["schemas"]["ConsentQualifyingEvent"];

const NOTE_MAX = 500;

function useRefreshGuard(contactId: string) {
  const queryClient = useQueryClient();
  return () => {
    for (const key of ["contactConsentGuard", "contact-consent"]) {
      queryClient.invalidateQueries({ queryKey: [key, contactId] });
    }
  };
}

/**
 * The signed-in member's "Known personally" mark on a contact, beside the
 * correspondence answer it changes. With no mark of theirs it offers to set
 * one, with the reason required. With one, the guard names it and the member
 * can remove it. The guard shows a colleague's mark to no one else, so the
 * button only ever offers to remove the member's own.
 */
export function KnownPersonallyAction({
  contactId,
  event,
  mayWrite,
}: Readonly<{
  contactId: string;
  event: QualifyingEvent | undefined;
  mayWrite: boolean;
}>) {
  if (!mayWrite) {
    return null;
  }
  return event?.kind === "known_personally" ? (
    <RemoveKnownPersonally contactId={contactId} />
  ) : (
    <SetKnownPersonally contactId={contactId} />
  );
}

function SetKnownPersonally({ contactId }: Readonly<{ contactId: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const refresh = useRefreshGuard(contactId);
  const [asking, setAsking] = useState(false);
  const [note, setNote] = useState("");
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const label = t("consent.knownPersonallyReason");
  const mark = useMutation({
    mutationFn: async (words: string) =>
      unwrap(
        await api.PUT("/contacts/{id}/consent/known-personally", {
          params: { path: { id: contactId } },
          body: { note: words },
        }),
      ),
    onSuccess: () => {
      setAsking(false);
      setNote("");
      refresh();
    },
  });
  return (
    <>
      <Button variant="link" onClick={() => setAsking(true)}>
        {t("consent.knownPersonally")}
      </Button>
      <ConfirmModal
        open={asking}
        onClose={() => {
          setAsking(false);
          mark.reset();
          faults.show(new Map());
        }}
        title={t("consent.knownPersonallyTitle")}
        confirmLabel={t("consent.knownPersonallySave")}
        bodyRef={faultsRoot}
        onConfirm={() => {
          const blank = blankRequired(locale, { note: [undefined, note] });
          if (!faults.show(blank)) mark.mutate(note.trim());
        }}
        pending={mark.isPending}
        error={mark.isError ? problemMessageOf(mark.error, t) : null}
      >
        <p className="t-body">{t("consent.knownPersonallyBody")}</p>
        <Field label={label} required error={faults.of("note")}>
          {(control) => (
            <Textarea
              {...control}
              value={note}
              maxLength={NOTE_MAX}
              onChange={(event) => {
                setNote(event.target.value);
                faults.edited("note");
              }}
            />
          )}
        </Field>
      </ConfirmModal>
    </>
  );
}

function RemoveKnownPersonally({ contactId }: Readonly<{ contactId: string }>) {
  const t = useT();
  const refresh = useRefreshGuard(contactId);
  const [asking, setAsking] = useState(false);
  const unmark = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.DELETE("/contacts/{id}/consent/known-personally", {
          params: { path: { id: contactId } },
        }),
      ),
    onSuccess: () => {
      setAsking(false);
      refresh();
    },
  });
  return (
    <>
      <Button variant="link" onClick={() => setAsking(true)}>
        {t("consent.knownPersonallyRemove")}
      </Button>
      <ConfirmModal
        open={asking}
        onClose={() => {
          setAsking(false);
          unmark.reset();
        }}
        title={t("consent.knownPersonallyRemoveTitle")}
        confirmLabel={t("consent.knownPersonallyRemove")}
        confirmVariant="danger"
        onConfirm={() => unmark.mutate()}
        pending={unmark.isPending}
        error={unmark.isError ? problemMessageOf(unmark.error, t) : null}
      >
        <p className="t-body">{t("consent.knownPersonallyRemoveBody")}</p>
      </ConfirmModal>
    </>
  );
}

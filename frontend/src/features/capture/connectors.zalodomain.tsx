// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { Button, Field, TextInput } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { lockFor } from "../../format/settinglocks";
import { useT } from "../../i18n";
import { refusalSentences, unwrap } from "../../lib/problem";
import { SetupValue } from "./connectors.businesssetup";

export type ZaloDomainFile = components["schemas"]["ZaloDomainVerification"];

const ZALO_VERIFIER_SETTING = "capture.zalo_domain_verifier";

export const zaloDomainFileKey = [
  "channel-connections",
  "zalo-oa",
  "domain-verification",
] as const;

async function readZaloDomainFile(): Promise<ZaloDomainFile> {
  return unwrap(
    await api.GET("/channel-connections/zalo-oa/domain-verification"),
  );
}

async function saveZaloDomainFile(value: string): Promise<ZaloDomainFile> {
  return unwrap(
    await api.PUT("/channel-connections/zalo-oa/domain-verification", {
      body: { value },
    }),
  );
}

/** The file Zalo's domain check fetches, which Margince serves for the code an
 *  admin pastes. Shown under the domain, as Zalo's HTML file method asks for it. */
export function ZaloDomainFileStep() {
  const t = useT();
  const query = useQuery({
    queryKey: zaloDomainFileKey,
    queryFn: readZaloDomainFile,
  });
  const [open, setOpen] = useState<"edit" | "stop" | null>(null);
  const enter = useRef<HTMLButtonElement>(null);
  if (query.isError) return <ErrorLine error={query.error} />;
  if (!query.data) return null;
  const file = query.data;
  const lock = lockFor(file.locks, ZALO_VERIFIER_SETTING, t);
  const reason = lock.disabled ? lock.reason : undefined;
  return (
    <>
      <ZaloDomainFileServed file={file} />
      <ActionRow>
        <Button
          ref={enter}
          aria-haspopup="dialog"
          reason={reason}
          onClick={() => setOpen("edit")}
        >
          {t(
            file.fileName
              ? "addChannel.zalo.verifierChange"
              : "addChannel.zalo.verifierEnter",
          )}
        </Button>
        {file.fileName && (
          <Button
            aria-haspopup="dialog"
            reason={reason}
            onClick={() => setOpen("stop")}
          >
            {t("addChannel.zalo.verifierStop")}
          </Button>
        )}
      </ActionRow>
      {open === "edit" && (
        <ZaloDomainFileDialog
          current={file.fileName ?? ""}
          onClose={() => setOpen(null)}
        />
      )}
      {open === "stop" && file.fileName && (
        <ZaloDomainFileStop
          fileName={file.fileName}
          onClose={() => setOpen(null)}
          returnFocusTo={() => enter.current}
        />
      )}
    </>
  );
}

/** Where Zalo fetches the served file, once there is one. */
export function ZaloDomainFileServed({
  file,
}: Readonly<{ file: ZaloDomainFile }>) {
  const t = useT();
  if (!file.fileName) return null;
  return (
    <SetupValue
      label={t("addChannel.zalo.verifierFile")}
      copy={t("addChannel.zalo.copyVerifierFile")}
      value={file.fileUrl ?? file.fileName}
      help={t("addChannel.zalo.verifierServed")}
    />
  );
}

function useSaveZaloDomainFile(onSaved: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (value: string) => saveZaloDomainFile(value),
    onSuccess: (file) => {
      qc.setQueryData(zaloDomainFileKey, file);
      onSaved();
    },
  });
}

/** One field for what Zalo shows: the file's name, or its meta tag. The server
 *  reads either, so the screen sends the text as pasted. An empty field cannot
 *  be saved; stopping the file is its own confirmed action. */
export function ZaloDomainFileDialog({
  current,
  onClose,
}: Readonly<{ current: string; onClose: () => void }>) {
  const t = useT();
  const [draft, setDraft] = useState(current);
  const label = t("addChannel.zalo.verifierLabel");
  const save = useSaveZaloDomainFile(onClose);
  const refusal = refusalSentences(save.error, t, { value: label });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("addChannel.zalo.verifierTitle")}
      confirmLabel={t("addChannel.zalo.verifierSave")}
      confirmReason={
        draft.trim() === "" ? t("addChannel.zalo.verifierNeeded") : undefined
      }
      unsaved={draft !== current}
      pending={save.isPending}
      error={refusal.rest}
      onConfirm={() => save.mutate(draft)}
    >
      <Field
        label={label}
        hint={
          current === ""
            ? t("addChannel.zalo.verifierHint")
            : `${t("addChannel.zalo.verifierHint")} ${t("addChannel.zalo.verifierReplaces", { file: current })}`
        }
        error={refusal.byField.get("value")}
      >
        {(control) => (
          <TextInput
            {...control}
            autoComplete="off"
            spellCheck={false}
            value={draft}
            readOnly={save.isPending}
            onChange={(event) => {
              setDraft(event.target.value);
              // A reset clears isPending too, so only a settled refusal is cleared.
              if (save.isError) save.reset();
            }}
          />
        )}
      </Field>
    </ConfirmModal>
  );
}

/** Asks before the served file goes, since Zalo can then no longer check the
 *  domain with it. */
export function ZaloDomainFileStop({
  fileName,
  onClose,
  returnFocusTo,
}: Readonly<{
  fileName: string;
  onClose: () => void;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const stop = useSaveZaloDomainFile(onClose);
  return (
    <ConfirmModal
      open
      onClose={onClose}
      title={t("addChannel.zalo.verifierStopTitle")}
      confirmLabel={t("addChannel.zalo.verifierStop")}
      cancelLabel={t("addChannel.zalo.verifierKeep")}
      confirmVariant="danger"
      pending={stop.isPending}
      error={stop.isError ? refusalSentences(stop.error, t, {}).rest : null}
      returnFocusTo={returnFocusTo}
      onConfirm={() => stop.mutate("")}
    >
      <p>{t("addChannel.zalo.verifierStopBody", { file: fileName })}</p>
    </ConfirmModal>
  );
}

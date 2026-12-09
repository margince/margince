// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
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
  const [open, setOpen] = useState(false);
  if (query.isError) return <ErrorLine error={query.error} />;
  if (!query.data) return null;
  const file = query.data;
  const lock = lockFor(file.locks, ZALO_VERIFIER_SETTING, t);
  return (
    <>
      <ZaloDomainFileServed file={file} />
      <div>
        <Button
          aria-haspopup="dialog"
          reason={lock.disabled ? lock.reason : undefined}
          onClick={() => setOpen(true)}
        >
          {t(
            file.fileName
              ? "addChannel.zalo.verifierChange"
              : "addChannel.zalo.verifierEnter",
          )}
        </Button>
      </div>
      {open && <ZaloDomainFileDialog onClose={() => setOpen(false)} />}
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

/** One field for what Zalo shows: the file's name, or its meta tag. The server
 *  reads either, so the screen sends the text as pasted. */
export function ZaloDomainFileDialog({
  onClose,
}: Readonly<{ onClose: () => void }>) {
  const t = useT();
  const qc = useQueryClient();
  const [draft, setDraft] = useState("");
  const label = t("addChannel.zalo.verifierLabel");
  const save = useMutation({
    mutationFn: (value: string) => saveZaloDomainFile(value),
    onSuccess: (file) => {
      qc.setQueryData(zaloDomainFileKey, file);
      onClose();
    },
  });
  const refusal = refusalSentences(save.error, t, { value: label });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("addChannel.zalo.verifierTitle")}
      confirmLabel={t("addChannel.zalo.verifierSave")}
      unsaved={draft !== ""}
      pending={save.isPending}
      error={refusal.rest}
      onConfirm={() => save.mutate(draft)}
    >
      <Field
        label={label}
        hint={t("addChannel.zalo.verifierHint")}
        error={refusal.byField.get("value")}
      >
        {(control) => (
          <TextInput
            {...control}
            autoComplete="off"
            spellCheck={false}
            value={draft}
            onChange={(event) => {
              setDraft(event.target.value);
              save.reset();
            }}
          />
        )}
      </Field>
    </ConfirmModal>
  );
}

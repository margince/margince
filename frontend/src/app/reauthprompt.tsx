// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import { Button } from "../design-system/button";
import { ConfirmModal } from "../design-system/confirmmodal";
import { Field, TextInput } from "../design-system/field";
import { usePasswordReveal } from "../design-system/passwordreveal";
import { useFieldFaults } from "../design-system/savepage";
import { MfaCodeField } from "../features/sign-in/mfacode";
import { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { writeFailureKey } from "../lib/connectivity";
import { blankRequired, problemCode } from "../lib/problem";
import { onReauthentication } from "../lib/reauthentication";

type Proof = "password" | "code";

/** Why a proof was refused, in the reader's words. */
export function reauthRefusalKey(
  status: number,
  code: string | null,
  proof: Proof,
): MessageKey {
  if (status === 429) {
    return proof === "password" ? "mfa.tooManyPasswords" : "mfa.tooManyCodes";
  }
  switch (code) {
    case "current_password_invalid":
      return "password.currentWrong";
    case "account_locked":
      return "password.locked";
    case "mfa_code_invalid":
      return "mfa.codeRefused";
    default:
      return "password.errorGeneric";
  }
}

/** The dialog an admin act opens when the server asks for a recent sign-in.
 *  A proof sends the refused act once more; Cancel leaves it refused. */
export function ReauthenticationPrompt() {
  const t = useT();
  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const [open, setOpen] = useState(false);
  const [proof, setProof] = useState<Proof>("password");
  const [value, setValue] = useState("");
  const [refusal, setRefusal] = useState<MessageKey | null>(null);
  const [pending, setPending] = useState(false);
  const settle = useRef<((proved: boolean) => void) | null>(null);
  const reveal = usePasswordReveal({
    show: t("auth.showPassword"),
    hide: t("auth.hidePassword"),
  });

  useEffect(() => {
    const stop = onReauthentication(
      () =>
        new Promise<boolean>((resolve) => {
          settle.current = resolve;
          setValue("");
          setRefusal(null);
          setOpen(true);
        }),
    );
    // A prompt that goes away unanswered, such as on sign-out, refuses the
    // act. Left pending, the shared question would block every later one.
    return () => {
      stop();
      settle.current?.(false);
      settle.current = null;
    };
  }, []);

  const finish = (proved: boolean) => {
    settle.current?.(proved);
    settle.current = null;
    setOpen(false);
  };

  const submit = async () => {
    const label = proof === "password" ? t("password.current") : t("mfa.code");
    if (faults.show(blankRequired(locale, { [proof]: [label, value] }))) {
      return;
    }
    setPending(true);
    const body = proof === "password" ? { password: value } : { code: value };
    try {
      const { response, error } = await api.POST("/auth/reauthenticate", {
        body,
      });
      if (response.ok) {
        finish(true);
        return;
      }
      setRefusal(reauthRefusalKey(response.status, problemCode(error), proof));
    } catch (failure) {
      setRefusal(writeFailureKey(failure) ?? "password.errorGeneric");
    } finally {
      setPending(false);
    }
  };

  const switchProof = () => {
    setProof(proof === "password" ? "code" : "password");
    setValue("");
    setRefusal(null);
  };

  return (
    <ConfirmModal
      open={open}
      onClose={() => finish(false)}
      intent="form"
      title={t("reauth.title")}
      confirmLabel={t("reauth.confirm")}
      onConfirm={() => void submit()}
      pending={pending}
      bodyRef={faultsRoot}
    >
      <p>{t("reauth.body")}</p>
      {proof === "password" ? (
        <Field
          label={t("password.current")}
          hint={t("mfa.passwordHint")}
          required
          error={
            faults.of("password") ?? (refusal === null ? undefined : t(refusal))
          }
          trailing={reveal.trailing}
        >
          {(control) => (
            <TextInput
              {...control}
              type={reveal.type}
              name="current-password"
              autoComplete="current-password"
              value={value}
              onChange={(event) => {
                setValue(event.target.value);
                faults.edited("password");
              }}
            />
          )}
        </Field>
      ) : (
        <MfaCodeField
          label={t("mfa.code")}
          error={
            faults.of("code") ?? (refusal === null ? undefined : t(refusal))
          }
          value={value}
          onChange={(next) => {
            setValue(next);
            faults.edited("code");
          }}
        />
      )}
      <Button variant="ghost" onClick={switchProof}>
        {proof === "password" ? t("reauth.useCode") : t("reauth.usePassword")}
      </Button>
      <p>{t("reauth.providerHint")}</p>
    </ConfirmModal>
  );
}

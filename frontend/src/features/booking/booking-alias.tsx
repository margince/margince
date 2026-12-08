// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Field, TextInput } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { type Translator, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import {
  faultSentenceFor,
  problemFieldErrorsOf,
  unwrap,
} from "../../lib/problem";

type Profile = components["schemas"]["SchedulingProfile"];

// The refusal codes PUT /scheduling/profile/alias answers on `alias`.
const ALIAS_ERRORS: Readonly<Record<string, MessageKey>> = {
  too_short: "scheduling.alias.error.too_short",
  too_long: "scheduling.alias.error.too_long",
  invalid: "scheduling.alias.error.invalid",
  reserved: "scheduling.alias.error.reserved",
  taken: "scheduling.alias.error.taken",
  no_booking_link: "scheduling.alias.error.no_booking_link",
};

/** The server's normalization, so the preview shows the address it will save. */
export function normalizeAlias(raw: string): string {
  return raw.trim().toLowerCase();
}

/** The path an alias makes. Only the server's public_url is a whole address. */
export function aliasPath(alias: string): string {
  return `/book/${alias}`;
}

/**
 * The address guests use now: the server's public_url, or the bare path when
 * no public origin is configured, as the other link surfaces show it.
 */
export function currentBookingAddress(profile: Profile, alias: string): string {
  return profile.public_url ?? aliasPath(alias);
}

/** The server's refusal of an alias, in the reader's words, if it names the field. */
export function aliasError(t: Translator, error: unknown): string | undefined {
  const problem = problemFieldErrorsOf(error).find((p) => p.field === "alias");
  if (!problem) return undefined;
  const key = ALIAS_ERRORS[problem.code];
  return key ? t(key) : faultSentenceFor(problem, t);
}

export function useSaveAlias() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (alias: string) =>
      unwrap(await api.PUT("/scheduling/profile/alias", { body: { alias } })),
    onSuccess: (profile) => {
      client.setQueryData(["scheduling-profile"], profile);
    },
  });
}

/**
 * The host's short booking address, as a field of the link drawer. The
 * drawer's Save link saves it; this field has no button of its own.
 */
export function BookingAliasField({
  profile,
  value,
  onChange,
  error,
}: Readonly<{
  profile: Profile;
  value: string;
  onChange: (value: string) => void;
  error?: string;
}>) {
  const t = useT();
  const next = normalizeAlias(value);
  return (
    <>
      <Field
        label={t("scheduling.alias.label")}
        hint={t("scheduling.alias.help")}
        error={error}
      >
        {(control) => (
          <TextInput
            {...control}
            value={value}
            maxLength={200}
            autoComplete="off"
            spellCheck={false}
            onChange={(event) => onChange(event.target.value)}
          />
        )}
      </Field>
      {next !== "" && next !== (profile.alias ?? "") && (
        <p className="t-caption">
          {t("scheduling.alias.preview", { path: aliasPath(next) })}
        </p>
      )}
    </>
  );
}

/**
 * Asks before a short address is changed or removed, because the old address
 * stops working at once. `alias` is the address about to be saved.
 */
export function AliasChangeConfirm({
  profile,
  alias,
  pending,
  onClose,
  onConfirm,
}: Readonly<{
  profile: Profile;
  alias: string | null;
  pending: boolean;
  onClose: () => void;
  onConfirm: () => void;
}>) {
  const t = useT();
  return (
    <ConfirmModal
      open={alias !== null}
      onClose={onClose}
      title={
        alias === ""
          ? t("scheduling.alias.clearTitle")
          : t("scheduling.alias.changeTitle")
      }
      confirmLabel={
        alias === ""
          ? t("scheduling.alias.clear")
          : t("scheduling.alias.confirmChange")
      }
      pending={pending}
      onConfirm={onConfirm}
    >
      <p>
        {t("scheduling.alias.changeHelp", {
          old: currentBookingAddress(profile, profile.alias ?? ""),
        })}
      </p>
    </ConfirmModal>
  );
}

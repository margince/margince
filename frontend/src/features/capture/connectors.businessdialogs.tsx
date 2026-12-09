// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type UseMutationResult,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { TeamPicker } from "../../components/readerteam";
import { Field, TextInput } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { blankRequired, problemMessageOf } from "../../lib/problem";
import {
  type BusinessAccount,
  type BusinessDraft,
  type BusinessProvider,
  blankBusinessDraft,
  businessAccountsKey,
  businessFields,
  businessReplaceHelp,
  type CreatedBusinessAccount,
  changeBusinessVisibility,
  createBusinessAccount,
  replaceBusinessCredentials,
} from "./connectors.businessapi";
import { PROVIDER_LINKS } from "./connectors.businesssetup";
import { readerFields, updateCachedConnection } from "./connectors.channelrows";
import {
  BusinessVisibilityDialog,
  readersDifferMessage,
  seatTeamOf,
} from "./connectors.telegrambusiness.dialogs";
import { WhatsAppNumberStep } from "./connectors.whatsappsetup";

/** The connect form of a provider. The guided steps open it and keep the new
 *  account for the steps after it. */
export function ConnectBusinessDialog({
  provider,
  teams,
  onClose,
  onCreated,
}: Readonly<{
  provider: BusinessProvider;
  teams: readonly components["schemas"]["Team"][];
  onClose: () => void;
  onCreated: (created: CreatedBusinessAccount) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [draft, setDraft] = useState(blankBusinessDraft);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const connect = useMutation({
    mutationFn: (values: BusinessDraft) =>
      createBusinessAccount(provider, values),
    gcTime: 0,
    onSuccess: (result) => {
      connect.reset();
      setDraft(blankBusinessDraft);
      onCreated(result);
    },
    onError: (error) => {
      const seated = seatTeamOf(error);
      if (seated) {
        setDraft((current) => ({ ...current, readerTeamId: seated }));
      }
    },
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t(
        provider === "whatsapp"
          ? "connectors.business.enterWhatsApp"
          : "connectors.business.enterZalo",
      )}
      confirmLabel={t(
        provider === "whatsapp"
          ? "connectors.whatsapp.verifyAndConnect"
          : "connectors.business.connect",
      )}
      unsaved={Object.values(draft).some((value) => value !== "")}
      bodyRef={faultsRoot}
      pending={connect.isPending}
      error={
        connect.isError
          ? (readersDifferMessage(connect.error, teams, t) ??
            problemMessageOf(connect.error, t))
          : null
      }
      onConfirm={() => {
        const required: Record<string, [string, string]> = {
          readerTeamId: [t("sharedMailboxes.readerTeam"), draft.readerTeamId],
        };
        for (const field of businessFields[provider])
          required[field.key] = [t(field.label), draft[field.key]];
        if (provider === "whatsapp")
          required.phoneNumberId = [
            t("connectors.whatsapp.pickNumber"),
            draft.phoneNumberId,
          ];
        const blank = blankRequired(locale, required);
        if (!faults.show(blank)) connect.mutate(draft);
      }}
    >
      <div className="form-stack">
        <p>{t("connectors.business.connectHelp")}</p>
        {provider === "whatsapp" && (
          <p>
            <OffsiteLink href={PROVIDER_LINKS.metaTokenGuide}>
              {t("connectors.business.metaTokenGuide")}
              <NewTabMark size={14} />
            </OffsiteLink>
          </p>
        )}
        {businessFields[provider].map((field) => (
          <Field
            key={field.key}
            label={t(field.label)}
            required
            hint={field.hint && t(field.hint)}
            error={faults.of(field.key)}
          >
            {(control) => (
              <TextInput
                {...control}
                type={field.secret ? "password" : "text"}
                autoComplete={field.secret ? "new-password" : "off"}
                value={draft[field.key]}
                onChange={(event) => {
                  setDraft({ ...draft, [field.key]: event.target.value });
                  faults.edited(field.key);
                }}
              />
            )}
          </Field>
        ))}
        {provider === "whatsapp" && (
          <WhatsAppNumberStep
            wabaId={draft.wabaId}
            accessToken={draft.accessToken}
            value={draft.phoneNumberId}
            error={faults.of("phoneNumberId")}
            ready={() =>
              !faults.show(
                blankRequired(locale, {
                  wabaId: [t("connectors.business.wabaId"), draft.wabaId],
                  accessToken: [
                    t("connectors.business.accessToken"),
                    draft.accessToken,
                  ],
                }),
              )
            }
            onPick={(number) => {
              setDraft({
                ...draft,
                phoneNumberId: number.id,
                displayPhoneNumber: number.displayPhoneNumber,
              });
              faults.edited("phoneNumberId");
            }}
          />
        )}
        <TeamPicker
          teams={teams}
          value={draft.readerTeamId}
          error={faults.of("readerTeamId")}
          onChange={(readerTeamId) => {
            setDraft({ ...draft, readerTeamId });
            faults.edited("readerTeamId");
          }}
        />
      </div>
    </ConfirmModal>
  );
}

export function BusinessReadersDialog({
  provider,
  account,
  teams,
  onClose,
  onDone,
}: Readonly<{
  provider: BusinessProvider;
  account: BusinessAccount;
  teams: readonly components["schemas"]["Team"][];
  onClose: () => void;
  onDone: () => void;
}>) {
  const qc = useQueryClient();
  return (
    <BusinessVisibilityDialog
      owner={account.name}
      mailVisibility={account.mailVisibility}
      teams={teams}
      readerTeamId={account.readerTeamId}
      patch={async (next, team) => {
        const changed = await changeBusinessVisibility(
          provider,
          account.id,
          next,
          team,
        );
        void updateCachedConnection(
          qc,
          businessAccountsKey(provider),
          account.id,
          readerFields(changed, team),
        );
      }}
      onClose={onClose}
      onDone={onDone}
    />
  );
}

export function BusinessCredentialsDialog({
  provider,
  account,
  onClose,
  onDone,
}: Readonly<{
  provider: BusinessProvider;
  account: BusinessAccount;
  onClose: () => void;
  onDone: () => void;
}>) {
  const t = useT();
  const [draft, setDraft] = useState(blankBusinessDraft);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const { locale } = useLocale();
  const fields = businessFields[provider].filter((field) => field.secret);
  const replace = useMutation({
    mutationFn: (values: BusinessDraft) =>
      replaceBusinessCredentials(provider, account.id, values),
    gcTime: 0,
    onSuccess: () => {
      setDraft(blankBusinessDraft);
      onDone();
    },
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.business.replaceCredentials")}
      confirmLabel={t("connectors.business.replaceCredentials")}
      unsaved={fields.some((field) => draft[field.key] !== "")}
      bodyRef={faultsRoot}
      pending={replace.isPending}
      error={replace.isError ? problemMessageOf(replace.error, t) : null}
      onConfirm={() => {
        const required: Record<string, [string, string]> = {};
        for (const field of fields)
          required[field.key] = [t(field.label), draft[field.key]];
        if (!faults.show(blankRequired(locale, required)))
          replace.mutate(draft);
      }}
    >
      <p>{t(businessReplaceHelp[provider])}</p>
      <div className="form-stack">
        {fields.map((field) => (
          <Field
            key={field.key}
            label={t(field.label)}
            required
            hint={field.hint && t(field.hint)}
            error={faults.of(field.key)}
          >
            {(control) => (
              <TextInput
                {...control}
                type="password"
                autoComplete="new-password"
                value={draft[field.key]}
                onChange={(event) => {
                  setDraft({ ...draft, [field.key]: event.target.value });
                  faults.edited(field.key);
                }}
              />
            )}
          </Field>
        ))}
      </div>
    </ConfirmModal>
  );
}

export function DisconnectAccountDialog({
  account,
  disconnect,
  returnFocusTo,
  onClose,
}: Readonly<{
  account: BusinessAccount | null;
  disconnect: UseMutationResult<unknown, Error, BusinessAccount>;
  returnFocusTo: () => HTMLElement | null;
  onClose: () => void;
}>) {
  const t = useT();
  return (
    <ConfirmModal
      open={account !== null}
      // A removed account takes its row and menu with it once the list reloads.
      returnFocusTo={returnFocusTo}
      onClose={onClose}
      title={t("connectors.business.disconnectTitle", {
        name: account?.name ?? "",
      })}
      confirmLabel={t("connectors.disconnect")}
      confirmVariant="danger"
      pending={disconnect.isPending}
      error={disconnect.isError ? problemMessageOf(disconnect.error, t) : null}
      onConfirm={() => {
        if (account) disconnect.mutate(account);
      }}
    >
      <p>{t("connectors.business.disconnectHelp")}</p>
    </ConfirmModal>
  );
}

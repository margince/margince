// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { api } from "../../api/client";
import { Button, Modal } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import {
  CopyableText,
  useClipboardCopy,
} from "../../design-system/clipboardcopy";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type {
  BusinessAccount,
  BusinessProvider,
  WhatsAppSetup,
} from "./connectors.businessapi";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";
import "./connectors.css";

type SetupValues = Readonly<{
  provider: BusinessProvider;
  webhookUrl?: string;
  verifyToken?: string;
  revealToken?: ReactNode;
}>;

/** A value to paste somewhere else: its name, then the value whole with a
 *  worded Copy verb beside it, as every other copy row in the app reads. */
export function SetupValue({
  label,
  hideLabel,
  help,
  copy,
  value,
  fallback,
}: Readonly<{
  label: string;
  hideLabel?: boolean;
  help?: string;
  copy: string;
  value?: string;
  fallback?: ReactNode;
}>) {
  if (!value && !fallback) {
    return null;
  }
  return (
    <div className="setup-value">
      {!hideLabel && <span className="t-label">{label}</span>}
      {value ? (
        <SetupValueCopy label={label} copy={copy} value={value} />
      ) : (
        fallback
      )}
      {value && help && <p className="t-caption">{help}</p>}
    </div>
  );
}

function SetupValueCopy({
  label,
  copy,
  value,
}: Readonly<{ label: string; copy: string; value: string }>) {
  const t = useT();
  const clipboard = useClipboardCopy(value, {
    copy: t("connectors.business.copy"),
    copied: t("connectors.business.copied"),
    remedy: t("connectors.business.copyRemedy"),
  });
  return (
    <div className="setup-value-row">
      <CopyableText text={value} label={label} />
      <Button
        aria-label={
          clipboard.copied
            ? t("connectors.business.copiedField", { field: label })
            : copy
        }
        onClick={clipboard.copy}
      >
        {clipboard.label}
      </Button>
      {clipboard.notice}
    </div>
  );
}

/** What the account owner does in Telegram to link the bot. The Telegram
 *  Business card and the add-channel flow both show it. */
export function TelegramOwnerSteps({
  username,
}: Readonly<{ username: string }>) {
  const t = useT();
  const title = t("connectors.tgbiz.stepsTitle");
  return (
    <>
      <p>{title}</p>
      <Checklist label={title}>
        <ChecklistStep
          state="open"
          title={t("connectors.tgbiz.ownerOpen")}
          caption={t("connectors.tgbiz.ownerOpenHelp")}
        />
        <ChecklistStep state="open" title={t("connectors.tgbiz.ownerEnter")}>
          <SetupValue
            hideLabel
            label={t("addChannel.account.botName")}
            copy={t("addChannel.account.copyBotName")}
            value={`@${username}`}
          />
        </ChecklistStep>
        <ChecklistStep
          state="open"
          title={t("connectors.tgbiz.ownerChoose")}
          caption={t("connectors.tgbiz.ownerChooseHelp")}
        />
      </Checklist>
    </>
  );
}

function ZaloSetupSteps({ value }: Readonly<{ value: ReactNode }>) {
  const t = useT();
  return (
    <div className="form-stack">
      <Checklist>
        <ChecklistStep
          state="open"
          title={t("connectors.business.zaloPaste")}
          caption={t("connectors.business.zaloPasteHelp")}
        >
          {value}
        </ChecklistStep>
        <ChecklistStep
          state="open"
          title={t("connectors.business.zaloEventsTitle")}
          caption={t("connectors.business.zaloEvents")}
        />
        <ChecklistStep
          state="open"
          title={t("connectors.business.metaTest")}
          caption={t("connectors.business.testSetup")}
        />
      </Checklist>
      <p className="t-caption">{t("addChannel.zalo.console4")}</p>
      <p className="t-caption">{t("connectors.business.historyLimit")}</p>
    </div>
  );
}

// Every step stays open: the product cannot see Meta's or Zalo's console.
export function BusinessSetupInstructions({
  provider,
  webhookUrl,
  verifyToken,
  revealToken,
}: SetupValues) {
  const t = useT();
  const httpsUrl = webhookUrl?.startsWith("https://") ? webhookUrl : undefined;
  const missingUrl = (
    <p className="t-caption">{t("connectors.business.publicUrlMissing")}</p>
  );
  if (provider === "zalo-oa") {
    return (
      <ZaloSetupSteps
        value={
          <SetupValue
            label={t("connectors.business.webhookUrl")}
            copy={t("connectors.business.copyWebhook")}
            value={httpsUrl}
            fallback={missingUrl}
          />
        }
      />
    );
  }

  return (
    <Checklist>
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaOpen")}
        caption={t("connectors.business.metaNavigate")}
      >
        <OffsiteLink href="https://developers.facebook.com/apps/">
          {t("connectors.business.metaDashboard")}
          <NewTabMark size={14} />
        </OffsiteLink>
      </ChecklistStep>
      {/* Keep Meta's field names so they match the dashboard. */}
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaPaste")}
        caption={t("connectors.business.metaSave")}
      >
        <div className="form-stack">
          <SetupValue
            label={t("connectors.business.callbackUrl")}
            copy={t("connectors.business.copyCallback")}
            help={t("connectors.business.callbackHelp")}
            value={httpsUrl}
            fallback={missingUrl}
          />
          <SetupValue
            label={t("connectors.business.verifyToken")}
            copy={t("connectors.business.copyVerify")}
            help={t("connectors.business.tokenHelp")}
            value={verifyToken}
            fallback={revealToken}
          />
        </div>
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaFields")}
        caption={t("connectors.business.metaSubscribe")}
      />
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaConfirmAccount")}
        caption={t("connectors.business.metaAccountHelp")}
      >
        <Disclosure summary={t("connectors.business.metaAdmin")}>
          <p className="t-caption">
            {t("connectors.business.metaAccountCheck")}
          </p>
          <OffsiteLink href="https://developers.facebook.com/docs/graph-api/reference/whats-app-business-account/subscribed_apps/">
            {t("connectors.business.metaAccountDocs")}
            <NewTabMark size={14} />
          </OffsiteLink>
        </Disclosure>
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaTest")}
        caption={t("connectors.business.metaTestHelp")}
      />
    </Checklist>
  );
}

export function BusinessSetupGuide({
  onClose,
  error,
  setup,
  ...values
}: SetupValues &
  Readonly<{
    onClose: () => void;
    error?: string | null;
    setup?: WhatsAppSetup;
  }>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t(
          values.provider === "whatsapp"
            ? "connectors.business.metaTitle"
            : "connectors.business.setup",
        )}
      </Heading>
      <div className="form-stack">
        {setup && <WhatsAppSetupFacts setup={setup} />}
        <BusinessSetupInstructions {...values} />
        {error && <ErrorLine>{error}</ErrorLine>}
      </div>
    </Modal>
  );
}

export function BusinessSetupDialog({
  provider,
  account,
  onClose,
}: Readonly<{
  provider: BusinessProvider;
  account: BusinessAccount;
  onClose: () => void;
}>) {
  const t = useT();
  const verification = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.GET("/channel-connections/whatsapp/{id}/verification", {
          params: { path: { id } },
          cache: "no-store",
        }),
      ),
    gcTime: 0,
  });
  return (
    <BusinessSetupGuide
      onClose={onClose}
      provider={provider}
      webhookUrl={account.webhookUrl}
      verifyToken={verification.data?.verifyToken}
      revealToken={
        <Button
          pending={verification.isPending}
          onClick={() => verification.mutate(account.id)}
        >
          {t("connectors.business.showVerifyToken")}
        </Button>
      }
      error={
        verification.isError ? problemMessageOf(verification.error, t) : null
      }
    />
  );
}

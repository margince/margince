// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { Button, Modal } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import {
  CopyableRow,
  useClipboardCopy,
} from "../../design-system/clipboardcopy";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { VENDOR_CONSOLE } from "../../lib/oauth-app";
import { problemMessageOf } from "../../lib/problem";
import {
  type BusinessAccount,
  type BusinessProvider,
  revealWhatsAppVerifyToken,
  type WhatsAppSetup,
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
    <CopyableRow
      text={value}
      label={label}
      copy={clipboard}
      button={{
        name: clipboard.copied
          ? t("connectors.business.copiedField", { field: label })
          : copy,
      }}
    />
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

/** The provider pages a setup step sends an admin to: the provider's own
 *  guide to the step, and the tool where the step is done. */
export const PROVIDER_LINKS = {
  zaloConsole: "https://developers.zalo.me/",
  zaloSetupGuide:
    "https://developers.zalo.me/docs/official-account/bat-dau/khoi-tao-ung-dung",
  zaloTokenGuide:
    "https://developers.zalo.me/docs/official-account/bat-dau/xac-thuc-va-uy-quyen-cho-ung-dung-new",
  zaloApiExplorer: "https://developers.zalo.me/tools/explorer",
  zaloOaChat: "https://oa.zalo.me/chat",
  whatsappWeb: "https://web.whatsapp.com/",
  telegramBotFather: "https://t.me/BotFather",
  metaDashboard: VENDOR_CONSOLE.meta,
  metaGetStarted:
    "https://developers.facebook.com/documentation/business-messaging/whatsapp/get-started",
  metaSystemUsers: "https://business.facebook.com/settings/system-users",
  metaTokenGuide:
    "https://developers.facebook.com/documentation/business-messaging/whatsapp/access-tokens/",
  metaWebhookGuide:
    "https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/create-webhook-endpoint/",
  metaSubscribedApps:
    "https://developers.facebook.com/docs/graph-api/reference/whats-app-business-account/subscribed_apps/",
} as const;

export type ProviderLink = Readonly<{
  href: (typeof PROVIDER_LINKS)[keyof typeof PROVIDER_LINKS];
  label: MessageKey;
}>;

/** The Zalo app's console and Zalo's guide to it, where the app, its domain
 *  and its webhook are all set. */
export const ZALO_APP_LINKS: readonly ProviderLink[] = [
  { href: PROVIDER_LINKS.zaloConsole, label: "addChannel.zalo.consoleLink" },
  { href: PROVIDER_LINKS.zaloSetupGuide, label: "addChannel.zalo.guideLink" },
];

/** A step's way out to the provider: the tool first, then its guide. */
export function StepLinks({
  links,
}: Readonly<{ links: readonly ProviderLink[] }>) {
  const t = useT();
  return (
    <div className="setup-links">
      {links.map((link) => (
        <OffsiteLink key={link.href} href={link.href}>
          {t(link.label)}
          <NewTabMark size={14} />
        </OffsiteLink>
      ))}
    </div>
  );
}

/** A webhook URL Meta or Zalo can call: they refuse plain http. */
export function httpsWebhook(url: string | undefined) {
  return url?.startsWith("https://") ? url : undefined;
}

/** The webhook steps on the app's Webhook page in Zalo. `last` is the step
 *  that follows: before a connect, copying the key Zalo now shows; after it,
 *  the test message. Until `loaded`, a missing URL may only be unread. */
export function ZaloWebhookSteps({
  webhookUrl,
  loaded = true,
  last,
}: Readonly<{ webhookUrl?: string; loaded?: boolean; last: ReactNode }>) {
  const t = useT();
  return (
    <Checklist label={t("connectors.business.zaloStepsLabel")}>
      <ChecklistStep
        state="open"
        title={t("connectors.business.zaloPaste")}
        caption={t("connectors.business.zaloPasteHelp")}
      >
        <SetupValue
          hideLabel
          label={t("connectors.business.webhookUrl")}
          copy={t("connectors.business.copyWebhook")}
          value={httpsWebhook(webhookUrl)}
          fallback={
            loaded && (
              <p className="t-caption">
                {t("connectors.business.publicUrlMissing")}
              </p>
            )
          }
        />
        <StepLinks links={ZALO_APP_LINKS} />
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("connectors.business.zaloEventsTitle")}
        caption={t("connectors.business.zaloEvents")}
      />
      {last}
    </Checklist>
  );
}

/** The webhook steps in Meta's app Configuration. `last` is what follows:
 *  the add-channel flow tests on its own step, so it passes nothing.
 *  `fields` adds the steps Meta's webhook check does not cover. */
export function WhatsAppWebhookSteps({
  webhookUrl,
  verifyToken,
  revealToken,
  last,
  fields = true,
}: Omit<SetupValues, "provider"> &
  Readonly<{ last?: ReactNode; fields?: boolean }>) {
  const t = useT();
  return (
    <Checklist label={t("connectors.business.metaStepsLabel")}>
      <ChecklistStep
        state="open"
        title={t("connectors.business.metaOpen")}
        caption={t("connectors.business.metaNavigate")}
      >
        <StepLinks
          links={[
            {
              href: PROVIDER_LINKS.metaDashboard,
              label: "connectors.business.metaDashboard",
            },
            {
              href: PROVIDER_LINKS.metaWebhookGuide,
              label: "connectors.business.metaWebhookGuide",
            },
          ]}
        />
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
            value={httpsWebhook(webhookUrl)}
            fallback={
              <p className="t-caption">
                {t("connectors.business.publicUrlMissing")}
              </p>
            }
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
      {fields && <WhatsAppFieldsStep />}
      {fields && <WhatsAppTestNumberStep />}
      {last}
    </Checklist>
  );
}

/** Whom Meta's test number reaches. A callback Meta checked says nothing of
 *  it, so this step stays in view once the pasted values are done. */
export function WhatsAppTestNumberStep() {
  const t = useT();
  return (
    <ChecklistStep
      state="open"
      title={t("connectors.business.metaTestNumber")}
      caption={t("connectors.business.metaTestNumberHelp")}
    />
  );
}

/** Meta's message fields. A callback Meta checked says nothing of them, so
 *  this step stays in view once the pasted values are done. */
export function WhatsAppFieldsStep() {
  const t = useT();
  return (
    <ChecklistStep
      state="open"
      title={t("connectors.business.metaFields")}
      caption={t("connectors.business.metaSubscribe")}
    />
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
  if (provider === "zalo-oa") {
    return (
      <div className="form-stack">
        <ZaloWebhookSteps
          webhookUrl={webhookUrl}
          last={
            <ChecklistStep
              state="open"
              title={t("connectors.business.metaTest")}
              caption={t("connectors.business.testSetup")}
            />
          }
        />
        <p className="t-caption">{t("connectors.business.historyLimit")}</p>
      </div>
    );
  }
  return (
    <div className="form-stack">
      <WhatsAppWebhookSteps
        webhookUrl={webhookUrl}
        verifyToken={verifyToken}
        revealToken={revealToken}
        last={
          <>
            <ChecklistStep
              state="open"
              title={t("connectors.business.metaConfirmAccount")}
              caption={t("connectors.business.metaAccountHelp")}
            >
              <Disclosure summary={t("connectors.business.metaAdmin")}>
                <p className="t-caption">
                  {t("connectors.business.metaAccountCheck")}
                </p>
                <OffsiteLink href={PROVIDER_LINKS.metaSubscribedApps}>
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
          </>
        }
      />
      <p className="t-caption">{t("connectors.business.historyLimit")}</p>
    </div>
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

/** The owner's steps on their own, for a reader who may not start the guided
 *  setup, which also adds channels. */
export function TelegramOwnerGuide({
  username,
  onClose,
}: Readonly<{ username: string; onClose: () => void }>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t("connectors.business.setup")}
      </Heading>
      <div className="form-stack">
        <TelegramOwnerSteps username={username} />
      </div>
    </Modal>
  );
}

/** A number's verify token, read on the admin's press, never on render: the
 *  read is an admin's reveal of a secret. A reveal for another number, from
 *  before the step changed numbers, is not shown. */
export function useVerifyTokenReveal(id: string) {
  const t = useT();
  const verification = useMutation({
    mutationFn: revealWhatsAppVerifyToken,
    gcTime: 0,
  });
  const own = verification.variables === id;
  return {
    verifyToken: own ? verification.data : undefined,
    revealToken: (
      <Button
        pending={own && verification.isPending}
        onClick={() => verification.mutate(id)}
      >
        {t("connectors.business.showVerifyToken")}
      </Button>
    ),
    error:
      own && verification.isError
        ? problemMessageOf(verification.error, t)
        : null,
  };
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
  const reveal = useVerifyTokenReveal(account.id);
  return (
    <BusinessSetupGuide
      onClose={onClose}
      provider={provider}
      webhookUrl={account.webhookUrl}
      verifyToken={reveal.verifyToken}
      revealToken={reveal.revealToken}
      error={reveal.error}
    />
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { api } from "../../api/client";
import { Button, Modal } from "../../design-system/atoms";
import { CopyAction, CopyableText } from "../../design-system/clipboardcopy";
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

/** A value to paste somewhere else, with its Copy verb beside its name. */
export function SetupValue({
  label,
  help,
  copy,
  value,
  fallback,
}: Readonly<{
  label: string;
  help?: string;
  copy: string;
  value?: string;
  fallback?: ReactNode;
}>) {
  const t = useT();
  return (
    <div>
      <div>
        <strong className="t-label">{label}</strong>{" "}
        {value && (
          <CopyAction
            text={value}
            labels={{
              copy,
              copied: t("connectors.business.copiedField", { field: label }),
              remedy: t("connectors.business.copyRemedy"),
            }}
          />
        )}
      </div>
      {value ? <CopyableText text={value} label={label} /> : fallback}
      {help && <p>{help}</p>}
    </div>
  );
}

export function BusinessSetupInstructions({
  provider,
  webhookUrl,
  verifyToken,
  revealToken,
}: SetupValues) {
  const t = useT();
  const httpsUrl = webhookUrl?.startsWith("https://") ? webhookUrl : undefined;
  const missingUrl = <p>{t("connectors.business.publicUrlMissing")}</p>;
  if (provider === "zalo-oa") {
    return (
      <div className="form-stack">
        <p>{t("connectors.business.zaloSetup")}</p>
        <SetupValue
          label={t("connectors.business.webhookUrl")}
          copy={t("connectors.business.copyWebhook")}
          value={httpsUrl}
          fallback={missingUrl}
        />
        <p>{t("connectors.business.zaloEvents")}</p>
        <p>{t("connectors.business.testSetup")}</p>
        <p>{t("connectors.business.historyLimit")}</p>
      </div>
    );
  }

  return (
    <ol className="form-stack business-setup-steps">
      <li>
        <strong className="t-name">{t("connectors.business.metaOpen")}</strong>
        <p>
          <OffsiteLink href="https://developers.facebook.com/apps/">
            {t("connectors.business.metaDashboard")}
            <NewTabMark size={14} />
          </OffsiteLink>
        </p>
        <p>{t("connectors.business.metaNavigate")}</p>
      </li>
      <li>
        <div className="form-stack">
          <strong className="t-name">
            {t("connectors.business.metaPaste")}
          </strong>
          {/* Keep Meta's field names so they match the dashboard. */}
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
          <p>{t("connectors.business.metaSave")}</p>
        </div>
      </li>
      <li>
        <strong className="t-name">
          {t("connectors.business.metaFields")}
        </strong>
        <p>{t("connectors.business.metaSubscribe")}</p>
      </li>
      <li>
        <strong className="t-name">
          {t("connectors.business.metaConfirmAccount")}
        </strong>
        <p>{t("connectors.business.metaAccountHelp")}</p>
        <Disclosure summary={t("connectors.business.metaAdmin")}>
          <p>{t("connectors.business.metaAccountCheck")}</p>
          <OffsiteLink href="https://developers.facebook.com/docs/graph-api/reference/whats-app-business-account/subscribed_apps/">
            {t("connectors.business.metaAccountDocs")}
            <NewTabMark size={14} />
          </OffsiteLink>
        </Disclosure>
      </li>
      <li>
        <strong className="t-name">{t("connectors.business.metaTest")}</strong>
        <p>{t("connectors.business.metaTestHelp")}</p>
      </li>
    </ol>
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

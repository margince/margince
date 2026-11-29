// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { CopyableText } from "../../design-system/clipboardcopy";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type {
  BusinessAccount,
  BusinessProvider,
} from "./connectors.businessapi";

export function BusinessSetupInstructions({
  provider,
  webhookUrl,
}: Readonly<{ provider: BusinessProvider; webhookUrl?: string }>) {
  const t = useT();
  return (
    <div className="form-stack">
      <p>
        {t(
          provider === "whatsapp"
            ? "connectors.business.whatsappSetup"
            : "connectors.business.zaloSetup",
        )}
      </p>
      {webhookUrl?.startsWith("https://") ? (
        <CopyableText
          text={webhookUrl}
          label={t("connectors.business.webhookUrl")}
        />
      ) : (
        <p>{t("connectors.business.publicUrlMissing")}</p>
      )}
      <p>{t("connectors.business.testSetup")}</p>
      <p>{t("connectors.business.historyLimit")}</p>
    </div>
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
    <ConfirmModal
      open
      title={t("connectors.business.setup")}
      confirmLabel={t("connectors.business.done")}
      cancelLabel={t("common.close")}
      onClose={onClose}
      onConfirm={onClose}
      error={
        verification.isError ? problemMessageOf(verification.error, t) : null
      }
    >
      <BusinessSetupInstructions
        provider={provider}
        webhookUrl={account.webhookUrl}
      />
      {provider === "whatsapp" &&
        (verification.data ? (
          <CopyableText
            text={verification.data.verifyToken}
            label={t("connectors.business.verifyToken")}
          />
        ) : (
          <Button
            pending={verification.isPending}
            onClick={() => verification.mutate(account.id)}
          >
            {t("connectors.business.showVerifyToken")}
          </Button>
        ))}
    </ConfirmModal>
  );
}

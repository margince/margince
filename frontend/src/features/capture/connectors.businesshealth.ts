// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ProviderRowTone } from "../../design-system/providerrow";
import type { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";

type BusinessHealth = Readonly<{
  status: string;
  captureEnabled?: boolean;
  lastReceivedAt?: string | null;
  lastProcessedAt?: string | null;
  lastErrorClass?: string | null;
  canAskColleagues?: boolean | null;
}>;

export function businessAccountState(account: BusinessHealth): {
  tone: ProviderRowTone;
  label: MessageKey;
} {
  if (account.status === "pending_approval")
    return { tone: "warning", label: "connectors.tgbiz.statusPending" };
  if (account.status === "disconnected")
    return { tone: "default", label: "connectors.business.disconnected" };
  if (
    account.status !== "connected" ||
    account.lastErrorClass ||
    account.canAskColleagues === false
  )
    return { tone: "warning", label: "connectors.business.attention" };
  if (account.captureEnabled === false)
    return { tone: "default", label: "connectors.business.captureOff" };
  return {
    tone: "default",
    label: account.lastReceivedAt
      ? "connectors.business.receiving"
      : "connectors.business.awaiting",
  };
}

export function businessAccountProgress(
  account: BusinessHealth,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
): string {
  if (account.status === "disconnected") return t("connectors.tgbiz.offReason");
  const paused = account.captureEnabled === false;
  let explanation: MessageKey | undefined;
  if (account.canAskColleagues === false) {
    explanation = "connectors.tgbiz.replyPermissionMissing";
  } else if (account.status === "pending_approval") {
    explanation = "connectors.tgbiz.approveBeforeTest";
  } else if (account.status === "reauth_required") {
    explanation = "connectors.business.reauthHelp";
  } else if (account.lastErrorClass === "forbidden") {
    explanation = "connectors.business.permissionHelp";
  } else if (account.lastErrorClass) {
    explanation = "connectors.business.processingError";
  } else if (!paused) {
    explanation = "connectors.business.testSetup";
  }
  return [
    paused ? t("connectors.business.captureOffReason") : null,
    explanation ? t(explanation) : null,
    account.lastReceivedAt
      ? t("connectors.business.lastReceived", {
          date: date(account.lastReceivedAt),
        })
      : null,
    account.lastProcessedAt
      ? t("connectors.business.lastProcessed", {
          date: date(account.lastProcessedAt),
        })
      : null,
  ]
    .filter(Boolean)
    .join(" · ");
}

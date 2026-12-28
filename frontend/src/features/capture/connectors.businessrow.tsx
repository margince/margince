// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, type ReactNode, useState } from "react";
import { useAccountAttention } from "../../components/accountattention";
import { VISIBILITY_LABEL } from "../../components/readerteam";
import { Button } from "../../design-system/atoms";
import { ProviderRow } from "../../design-system/providerrow";
import { formatDateTime, formatNumber } from "../../format/format";
import { formatRelativeTime } from "../../format/relativetime";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { useViewerZone } from "../../lib/viewerzone";
import type {
  BusinessAccount,
  BusinessProvider,
  businessRefusalCopy,
} from "./connectors.businessapi";
import {
  businessAccountProgressLines,
  businessAccountState,
  colleagueBatchReasons,
  credentialRefusal,
  deliveriesRefused,
  mediaFailureReason,
  refusalReason,
  tokenRenewalTimes,
} from "./connectors.businesshealth";
import { FailedMediaNote } from "./connectors.businessmedia";
import type { CheckDialog } from "./connectors.businessproviders";
import {
  CaptureButton,
  type CaptureToggle,
  useCaptureFocus,
  useConnectionWriting,
} from "./connectors.channelrows";
import {
  handlingGap,
  useHandlingLine,
  withHandling,
} from "./connectors.conversationhandling";
import {
  metaAccess,
  metaAccessReason,
  metaAccessTimes,
} from "./connectors.metaaccess";
import { MessagingRowMenu } from "./connectors.rowmenu";
import {
  signupKindOf,
  WhatsAppReconnectButton,
} from "./connectors.whatsappreconnect";

// Refused deliveries and refused credentials are both fixed by new credentials.
// A refused credential is fixed only by new ones, so Replace credentials leads.
export function needsCredentials(account: BusinessAccount): boolean {
  return (
    deliveriesRefused(account) ||
    account.status === "reauth_required" ||
    account.lastErrorClass === "auth"
  );
}

import { useWhatsAppCheck } from "./connectors.whatsappsetup";
import { useZaloCheck } from "./connectors.zalocheck";

export function BusinessAccountRow({
  provider,
  account,
  mark,
  now,
  capture,
  teamName,
  onReaders,
  onPlan,
  onDisconnect,
  onSetup,
  Check,
  refusalCopy,
  reauthCopy,
  canManage,
  onRetry,
  retryOutcome,
  onCredentials,
  fixPrimary,
  reconnect,
}: Readonly<{
  account: BusinessAccount;
  provider: BusinessProvider;
  mark: ReactNode;
  /** The panel's clock, so one timer serves every row. */
  now: number;
  /** Present when this reader may pause and resume the account's capture. */
  capture?: CaptureToggle;
  teamName: string;
  onReaders?: () => void;
  /** Opens the account's conversation handling. */
  onPlan?: () => void;
  onDisconnect?: () => void;
  onSetup: () => void;
  /** Check setup, which asks the provider about the account again, when the
   *  provider offers it for this account. */
  Check?: CheckDialog;
  refusalCopy: (typeof businessRefusalCopy)[BusinessProvider];
  /** Why the provider refused the credentials, where it says more than the
   *  plain advice to renew access. */
  reauthCopy?: MessageKey;
  canManage: boolean;
  onRetry?: () => void;
  retryOutcome: ReactNode;
  onCredentials?: () => void;
  /** The panel's first broken row draws its fix as the primary. */
  fixPrimary: boolean;
  /** This reader may run Connect with Meta again for the number. */
  reconnect: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const count = (value: number) => formatNumber(value, locale);
  const health = rowHealth(account, now, reconnect, refusalCopy, reauthCopy, {
    t,
    plural,
    date,
    count,
    relative: (instant) => formatRelativeTime(instant, locale, new Date(now)),
  });
  const access = health.metaAccess;
  const mediaFailure = mediaFailureReason(account, plural, count, date);
  const status = businessAccountState(account, health);
  const writing = useConnectionWriting(account.id);
  // Once Meta's access ends, only a new Connect with Meta renews it.
  const renewWithMeta = reconnect && access !== "lasting";
  const credentialsFirst =
    !renewWithMeta && onCredentials && needsCredentials(account);
  const capturing = account.captureEnabled !== false;
  const menuLabel = t("table.rowActions", { name: account.name });
  const row = useCaptureFocus(capturing, menuLabel, account.id);
  const [checking, setChecking] = useState(false);
  const handling = useHandlingLine(account.id, onPlan !== undefined);
  const gap = handlingGap(account.status, handling);
  const needsAttention = [
    mediaFailure !== null,
    gap.length > 0,
    handling.unavailable === true,
    Boolean(onRetry),
  ].some(Boolean);
  const anchor = useBusinessAttention(
    account,
    provider,
    status.tone,
    needsAttention,
    Check,
    canManage,
  );
  let action: ReactNode;
  if (renewWithMeta) {
    action = (
      <WhatsAppReconnectButton
        primary={fixPrimary}
        kind={signupKindOf(account)}
      />
    );
  } else if (credentialsFirst) {
    action = (
      <Button
        aria-haspopup="dialog"
        variant={fixPrimary ? "primary" : undefined}
        onClick={onCredentials}
      >
        {t("connectors.business.replaceCredentials")}
      </Button>
    );
  } else if (capture && !capturing) {
    action = (
      <CaptureButton
        toggle={capture}
        id={account.id}
        enabled
        focus={row.focus}
      />
    );
  }
  return (
    <div {...row.rowProps} id={anchor} tabIndex={-1}>
      <ProviderRow
        mark={mark}
        name={account.name}
        status={{ tone: status.tone, label: t(status.label) }}
        facts={withHandling(
          t("sharedMailboxes.readBy", {
            team: teamName,
            visibility: t(
              labelFor(VISIBILITY_LABEL, account.mailVisibility ?? "held"),
            ),
          }),
          handling.fact,
        )}
        reason={progressReason([
          ...businessAccountProgressLines(account, t, date, health),
          ...gap,
        ])}
        notice={retryOutcome}
        // Lost files, chats nobody handles and failed work keep the badge green.
        attention={needsAttention}
        action={action}
        menu={
          <MessagingRowMenu
            label={menuLabel}
            pending={writing}
            onReaders={onReaders}
            onPlan={onPlan}
            onCredentials={credentialsFirst ? undefined : onCredentials}
            capture={
              // Resume is the row's action unless credentials or Meta's renewal hold that place.
              capture &&
              (capturing || credentialsFirst || renewWithMeta) && (
                <CaptureButton
                  toggle={capture}
                  id={account.id}
                  enabled={!capturing}
                  focus={row.focus}
                />
              )
            }
            check={
              Check && canManage
                ? {
                    label: "connectors.whatsapp.checkSetup",
                    open: () => setChecking(true),
                  }
                : undefined
            }
            onSetup={onSetup}
            onRetry={onRetry}
            onDisconnect={onDisconnect}
          />
        }
      >
        {checking && Check && (
          <Check account={account} onClose={() => setChecking(false)} />
        )}
        <FailedMediaNote
          sentence={mediaFailure}
          latest={account.lastFailedMediaActivityId}
        />
      </ProviderRow>
    </div>
  );
}

/** What the row's state and reason are read with, beyond the account. A
 *  number's end of Meta access names its own fix, so it leads the renewal. */
function rowHealth(
  account: BusinessAccount,
  now: number,
  reconnect: boolean,
  refusalCopy: (typeof businessRefusalCopy)[BusinessProvider],
  reauthCopy: MessageKey | undefined,
  words: Readonly<{
    t: ReturnType<typeof useT>;
    plural: ReturnType<typeof usePlural>;
    date: (instant: string) => string;
    count: (value: number) => string;
    relative: (instant: string) => string;
  }>,
) {
  const { t, plural, date, count } = words;
  return {
    now,
    metaAccess: metaAccess(account, now),
    refusal: refusalReason(account, refusalCopy, plural, count, date),
    renewal:
      metaAccessReason(account, { t, date, now, reconnect }) ??
      credentialRefusal(account, t, reauthCopy),
    after: colleagueBatchReasons(account, plural, count),
    times: [
      ...tokenRenewalTimes(account, t, date, words.relative, now),
      ...metaAccessTimes(account, t, date, now),
    ],
  };
}

/** The row's reason, with its times on a line of their own under it. */
export function progressReason(lines: readonly string[]): ReactNode {
  return lines.map((line, index) => (
    <Fragment key={line}>
      {index > 0 && <br />}
      {line}
    </Fragment>
  ));
}

function useBusinessAttention(
  account: BusinessAccount,
  provider: BusinessProvider,
  tone: string,
  needsAttention: boolean,
  Check: CheckDialog | undefined,
  canManage: boolean,
) {
  const whatsapp = useWhatsAppCheck();
  const zalo = useZaloCheck();
  const check = provider === "whatsapp" ? whatsapp : zalo;
  return useAccountAttention(
    account.name,
    tone === "warning" || tone === "danger" || needsAttention,
    Check && canManage ? () => check(account.id) : undefined,
  );
}

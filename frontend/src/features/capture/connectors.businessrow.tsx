// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentType, Fragment, type ReactNode, useState } from "react";
import { VISIBILITY_LABEL } from "../../components/readerteam";
import { Button } from "../../design-system/atoms";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { ProviderRow } from "../../design-system/providerrow";
import { formatDateTime, formatNumber } from "../../format/format";
import { formatRelativeTime } from "../../format/relativetime";
import { useLocale, usePlural, useT } from "../../i18n";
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
  deliveriesRefused,
  refusalReason,
  renewalRefusalReason,
  tokenRenewalTimes,
} from "./connectors.businesshealth";
import {
  CaptureButton,
  type CaptureToggle,
  useCaptureFocus,
  useConnectionWriting,
} from "./connectors.channelrows";

export type CheckDialog = ComponentType<
  Readonly<{ account: BusinessAccount; onClose: () => void }>
>;

export function BusinessAccountRow({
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
  canManage,
  onRetry,
  retryOutcome,
  onCredentials,
}: Readonly<{
  account: BusinessAccount;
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
  canManage: boolean;
  onRetry?: () => void;
  retryOutcome: ReactNode;
  onCredentials?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const count = (value: number) => formatNumber(value, locale);
  const health = {
    now,
    refusal: refusalReason(account, refusalCopy, plural, count, date),
    renewal: renewalRefusalReason(account, t),
    after: colleagueBatchReasons(account, plural, count),
    times: tokenRenewalTimes(
      account,
      t,
      date,
      (instant) => formatRelativeTime(instant, locale, new Date(now)),
      now,
    ),
  };
  const status = businessAccountState(account, health);
  const writing = useConnectionWriting(account.id);
  const credentialsFirst =
    onCredentials &&
    (deliveriesRefused(account) || account.status === "reauth_required");
  const capturing = account.captureEnabled !== false;
  const menuLabel = t("table.rowActions", { name: account.name });
  const { row: captureRow, focus: captureFocus } = useCaptureFocus(
    capturing,
    menuLabel,
  );
  const [checking, setChecking] = useState(false);
  let action: ReactNode;
  if (credentialsFirst) {
    action = (
      <Button aria-haspopup="dialog" onClick={onCredentials}>
        {t("connectors.business.replaceCredentials")}
      </Button>
    );
  } else if (capture && !capturing) {
    action = (
      <CaptureButton
        toggle={capture}
        id={account.id}
        enabled
        focus={captureFocus}
      />
    );
  }
  return (
    <div ref={captureRow}>
      <ProviderRow
        mark={mark}
        name={account.name}
        status={{ tone: status.tone, label: t(status.label) }}
        facts={t("sharedMailboxes.readBy", {
          team: teamName,
          visibility: t(
            labelFor(VISIBILITY_LABEL, account.mailVisibility ?? "held"),
          ),
        })}
        reason={progressReason(
          businessAccountProgressLines(account, t, date, health),
        )}
        action={action}
        menu={
          <OverflowMenu label={menuLabel} pending={writing}>
            {onReaders && (
              <Button aria-haspopup="dialog" onClick={onReaders}>
                {t("connectors.tgbiz.changeReaders")}
              </Button>
            )}
            {onPlan && (
              <Button aria-haspopup="dialog" onClick={onPlan}>
                {t("chatplan.menu")}
              </Button>
            )}
            {onCredentials && !credentialsFirst && (
              <Button aria-haspopup="dialog" onClick={onCredentials}>
                {t("connectors.business.replaceCredentials")}
              </Button>
            )}
            {/* Resume is the row's action unless credentials hold that place. */}
            {capture && (capturing || credentialsFirst) && (
              <CaptureButton
                toggle={capture}
                id={account.id}
                enabled={!capturing}
                focus={captureFocus}
              />
            )}
            {Check && canManage && (
              <Button aria-haspopup="dialog" onClick={() => setChecking(true)}>
                {t("connectors.whatsapp.checkSetup")}
              </Button>
            )}
            <Button aria-haspopup="dialog" onClick={onSetup}>
              {t("connectors.business.setup")}
            </Button>
            {onRetry && (
              <Button onClick={onRetry}>
                {t("connectors.business.retryEvents")}
              </Button>
            )}
            {onDisconnect && (
              <Button
                variant="danger"
                aria-haspopup="dialog"
                onClick={onDisconnect}
              >
                {t("connectors.disconnect")}
              </Button>
            )}
          </OverflowMenu>
        }
      >
        {checking && Check && (
          <Check account={account} onClose={() => setChecking(false)} />
        )}
        {retryOutcome}
      </ProviderRow>
    </div>
  );
}

/** The row's reason, with its times on a line of their own under it. */
function progressReason(lines: readonly string[]): ReactNode {
  return lines.map((line, index) => (
    <Fragment key={line}>
      {index > 0 && <br />}
      {line}
    </Fragment>
  ));
}

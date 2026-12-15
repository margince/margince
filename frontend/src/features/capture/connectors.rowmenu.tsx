import type { ReactNode } from "react";
import { Button } from "../../design-system/atoms";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";

/** The … menu of every messaging row: bot, number, Official Account and
 *  business account alike. One order for all of them: the checks first, then
 *  the account's settings, then the retry, with Disconnect apart. */
export function MessagingRowMenu({
  label,
  pending,
  onReaders,
  onPlan,
  onCredentials,
  credentialsLabel = "connectors.business.replaceCredentials",
  capture,
  check,
  onSetup,
  onRetry,
  onDisconnect,
}: Readonly<{
  label: string;
  pending: boolean;
  onReaders?: () => void;
  onPlan?: () => void;
  onCredentials?: () => void;
  /** What replacing the credentials is called: a bot replaces its token. */
  credentialsLabel?: MessageKey;
  /** The pause or resume item, when the row's own action is not that. */
  capture?: ReactNode;
  check?: { label: MessageKey; open: () => void };
  onSetup?: () => void;
  onRetry?: () => void;
  onDisconnect?: () => void;
}>) {
  const t = useT();
  return (
    <OverflowMenu label={label} pending={pending} glyphs="action">
      <MenuGroup>
        {check && (
          <Button action="review" aria-haspopup="dialog" onClick={check.open}>
            {t(check.label)}
          </Button>
        )}
        {onSetup && (
          <Button action="setupGuide" aria-haspopup="dialog" onClick={onSetup}>
            {t("connectors.business.setup")}
          </Button>
        )}
        {onCredentials && (
          <Button
            action="credentials"
            aria-haspopup="dialog"
            onClick={onCredentials}
          >
            {t(credentialsLabel)}
          </Button>
        )}
        {onReaders && (
          <Button
            action="visibility"
            aria-haspopup="dialog"
            onClick={onReaders}
          >
            {t("connectors.tgbiz.changeReaders")}
          </Button>
        )}
        {onPlan && (
          <Button
            action="changeSettings"
            aria-haspopup="dialog"
            onClick={onPlan}
          >
            {t("chatplan.menu")}
          </Button>
        )}
        {capture}
        {onRetry && (
          <Button action="retry" onClick={onRetry}>
            {t("connectors.business.retryEvents")}
          </Button>
        )}
      </MenuGroup>
      {onDisconnect && (
        <MenuGroup>
          <Button
            action="disconnect"
            variant="danger"
            aria-haspopup="dialog"
            onClick={onDisconnect}
          >
            {t("connectors.disconnect")}
          </Button>
        </MenuGroup>
      )}
    </OverflowMenu>
  );
}

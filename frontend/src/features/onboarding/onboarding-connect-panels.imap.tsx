import { useT } from "../../i18n";
import { ImapMailboxForm } from "../capture/imap-connect-form";

// IMAP on the connect step is the Settings mailbox form, inline: one form for
// both surfaces, so its fields, limits and refusals cannot drift apart. The
// connect call returns before any mail is read, so the roster's live row is
// the only proof shown.
//
// `onDismiss` puts the form away without connecting: the reader changed their
// mind about this provider, not about the step, which the surface skips.
export function ImapConnectPanel({
  onDone,
  onDismiss,
  onPendingChange,
}: Readonly<{
  /** Closes the panel once the mailbox is live; the step is left from the
   * connect surface, never from here (see `OAuthReturnPanel`). */
  onDone: () => void;
  onDismiss: () => void;
  /** Told whenever the connect POST's in-flight state changes, so the caller
   * can hold its own ways off this form (another vendor, the skip) too. */
  onPendingChange?: (pending: boolean) => void;
}>) {
  const t = useT();
  return (
    <ImapMailboxForm
      dismissLabel={t("ob.s4.notNow")}
      onDismiss={onDismiss}
      onConnected={onDone}
      onPendingChange={onPendingChange}
      renderActions={(actions) => (
        <div className="ob-connect-actions">{actions}</div>
      )}
    />
  );
}

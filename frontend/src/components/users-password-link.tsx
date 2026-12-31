import { useCallback, useId, useRef, useState } from "react";
import { api } from "../api/client";
import { Button, Modal } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { CopyableRow, useClipboardCopy } from "../design-system/clipboardcopy";
import { Heading } from "../design-system/heading";
import { formatDateTime } from "../format/format";
import { useLocale, useT } from "../i18n";
import { problemMessage } from "../lib/problem";
import { useViewerZone } from "../lib/viewerzone";
import "./users-password-link.css";

// The set-password link an admin hands over where no outbound email is set up.
// It is a live credential, so only this screen's state holds it. `clear()`
// drops it with the dialog, and an answer that comes later is discarded. The
// member's row mints a new one.

type PasswordLink = Readonly<{ url: string; expiresAt: string }>;

type PasswordLinkState = Readonly<{
  pending: boolean;
  link: PasswordLink | null;
  error: string | null;
}>;

const idle: PasswordLinkState = { pending: false, link: null, error: null };

/** Mints links for the member rows and the invite, one held at a time. */
export function usePasswordLink() {
  const t = useT();
  const [state, setState] = useState<PasswordLinkState>(idle);
  // Only the latest request may land. It counts requests, not members, since
  // reopening one member makes two requests with the same member id.
  const latest = useRef(0);

  const clear = useCallback(() => {
    latest.current += 1;
    setState(idle);
  }, []);

  const mint = useCallback(
    async (userId: string) => {
      latest.current += 1;
      const request = latest.current;
      setState({ pending: true, link: null, error: null });
      try {
        const { data, error } = await api.POST("/users/{id}/password-link", {
          params: { path: { id: userId } },
        });
        if (latest.current !== request) {
          return;
        }
        setState(
          error
            ? { pending: false, link: null, error: problemMessage(error) }
            : {
                pending: false,
                error: null,
                link: {
                  url: data.set_password_url,
                  expiresAt: data.expires_at,
                },
              },
        );
      } catch {
        // Only a transport failure rejects. Unhandled, it would leave the
        // dialog on its pending line with no way to retry.
        if (latest.current === request) {
          setState({
            pending: false,
            link: null,
            error: t("users.link.offline"),
          });
        }
      }
    },
    [t],
  );

  return { state, mint, clear };
}

export function PasswordLinkModal({
  onClose,
  memberName,
  link,
  pending,
  error,
  onRetry,
}: Readonly<{
  onClose: () => void;
  memberName: string;
  link: PasswordLink | null;
  pending: boolean;
  error: string | null;
  onRetry: () => void;
}>) {
  const t = useT();
  const headingId = useId();
  return (
    <Modal open onClose={onClose} labelledBy={headingId} intent="confirm">
      <Heading size="large" id={headingId} className="t-h3 modal-title">
        {t("users.link.title", { name: memberName })}
      </Heading>
      {pending && <p>{t("users.link.pending")}</p>}
      {/* The member exists either way, so the retry sits inside the refusal. */}
      {error && (
        <Callout
          tone="danger"
          kind="outcome"
          title={t("users.link.failedTitle")}
          actions={
            <Button variant="primary" onClick={onRetry} disabled={pending}>
              {t("users.link.retry")}
            </Button>
          }
        >
          <p>{error}</p>
          <p>{t("users.link.failed")}</p>
        </Callout>
      )}
      {link && !pending && (
        <>
          <p>{t("users.link.body")}</p>
          <CopyableLink url={link.url} />
          <Expiry iso={link.expiresAt} />
        </>
      )}
      <div className="actions">
        <Button onClick={onClose}>{t("users.link.done")}</Button>
      </div>
    </Modal>
  );
}

// In the reader's own time zone, the clock they will quote to the member.
function Expiry({ iso }: Readonly<{ iso: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <p className="t-caption">
      <time dateTime={iso}>
        {t("users.link.expires", { when: formatDateTime(iso, locale, zone) })}
      </time>
    </p>
  );
}

function CopyableLink({ url }: Readonly<{ url: string }>) {
  const t = useT();
  const copy = useClipboardCopy(url, {
    copy: t("users.link.copy"),
    copied: t("users.link.copied"),
    remedy: t("users.link.copyFailed"),
  });
  return (
    <div className="users-link-row">
      <CopyableRow
        text={url}
        label={t("users.link.urlLabel")}
        copy={copy}
        testId="password-link-url"
      />
    </div>
  );
}

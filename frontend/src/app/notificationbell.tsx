// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useNoticeRead } from "../components/taskactions.rowwrites";
import { Badge, Button, Modal } from "../design-system/atoms";
import { Bell } from "../design-system/icons";
import { usePortalPanelFocus } from "../design-system/portalfocus";
import {
  NOTICE_READS,
  useMarkAllNoticesRead,
  useNotifications,
} from "../features/settings/notifications.queries";
import { formatBadgeCount } from "../format/badgecount";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { useFirstScreenSettled } from "../lib/journeymarks";
import { useClosesWithPage } from "../lib/pageleave";
import { useFoldedViewport } from "../lib/viewport";
import { NotificationCentre } from "./notificationcentre";
import { usePopoverDismiss } from "./popover";
import "./notificationbell.css";
import "./topbar-popover.css";

// The count a reader sees without opening anything, and the history behind
// it: an anchored panel under the strip, a full-screen sheet on a phone.
export function NotificationBell() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const panelId = useId();
  const headingId = useId();
  const phone = useFoldedViewport();
  // The bell is drawn at once; its read waits for the first screen's day.
  const notices = useNotifications({ enabled: useFirstScreenSettled() });
  // Both settles live here, not in the centre: a write still in flight when the
  // panel closes would lose the listener its invalidation rides on.
  const settleAll = useMarkAllNoticesRead();
  const settle = useNoticeRead(NOTICE_READS);

  // Every page carries the reader's whole unread total, so the first one's is
  // the badge and paging back never moves it.
  const unread = notices.data?.pages[0]?.unread_count ?? 0;

  const dismiss = useCallback(() => setOpen(false), []);
  usePopoverDismiss(open && !phone, panel, dismiss);
  // The phone sheet closes with its page by itself (`Modal`).
  useClosesWithPage({ open: open && !phone, close: dismiss });
  const panelFocus = usePortalPanelFocus({
    open: open && !phone,
    openedBy: "press",
    trigger,
    panel,
    landing: heading,
  });
  const shared = {
    query: notices,
    unread,
    settleAll,
    settle,
    heading,
    onActivate: dismiss,
  };

  return (
    <div className="notifbell">
      <Button
        variant="bare"
        iconOnly
        ref={trigger}
        // `aria-label` replaces the contents for the name, so the count joins it.
        aria-label={
          unread > 0
            ? plural("notifications.bellWaiting", unread, {
                count: formatNumber(unread, locale),
              })
            : t("notifications.bell")
        }
        // A region on a desktop, so no `aria-haspopup`; a modal sheet on a phone.
        aria-haspopup={phone ? "dialog" : undefined}
        aria-expanded={open}
        aria-controls={open && !phone ? panelId : undefined}
        onClick={() => setOpen((current) => !current)}
      >
        <Bell aria-hidden />
        <BellCount unread={unread} />
      </Button>
      {phone ? (
        <Modal
          intent="drawer"
          open={open}
          onClose={dismiss}
          labelledBy={headingId}
          initialFocusTo={() => heading.current}
          returnFocusTo={() => trigger.current}
        >
          <NotificationCentre frame="sheet" headingId={headingId} {...shared} />
        </Modal>
      ) : (
        open &&
        // Portalled: the strip clips what hangs below it.
        createPortal(
          <div
            className="notifbell-loose topbar-popover"
            ref={panel}
            id={panelId}
            {...panelFocus}
          >
            <NotificationCentre
              frame="popover"
              headingId={headingId}
              {...shared}
            />
          </div>,
          document.body,
        )
      )}
    </div>
  );
}

// No disc at zero: a "0" is a mark the eye stops on to learn there is nothing.
// Keyed by the figure, so each new figure arrives with one pop.
function BellCount({ unread }: Readonly<{ unread: number }>) {
  const { locale } = useLocale();
  if (unread <= 0) return null;
  return (
    <span className="notifbell-count" key={unread}>
      <Badge job="count" variant="primary" tone="accent">
        {formatBadgeCount(unread, locale)}
      </Badge>
    </span>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Where each class of notice reaches this reader. An admin never mutes a
// colleague's approvals, so there is no role gating: both endpoints read and
// write the calling seat's own rows. The classes are coarser than notice kinds.

import { Fragment, type ReactNode, useId, useState } from "react";
import { Button } from "../../design-system/button";
import { Callout } from "../../design-system/callout";
import { describedByIds } from "../../design-system/describedby";
import { OffsiteLink } from "../../design-system/offsitelink";
import { Panel, PanelBody, PanelGroupHead } from "../../design-system/panel";
import { PanelNotices } from "../../design-system/panelnotices";
import { QueryStates } from "../../design-system/querystates";
import { useSaveDraft } from "../../design-system/savepage";
import { Select } from "../../design-system/select";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useHoldsAdminRole } from "../../lib/capability";
import { labelFor, UNKNOWN_VALUE_LABEL, valueFor } from "../../lib/labelfor";
import {
  type BrowserNotificationPermission,
  requestNotificationPermission,
  useNotificationPermission,
} from "../../lib/notificationpermission";
import {
  type NotificationClass,
  type NotificationDelivery,
  type NotificationPreference,
  useNotificationPreferences,
  useSaveNotificationPreference,
} from "./notifications.queries";

/** The four deliveries, in the order the dropdown offers them. */
const CHOICES = ["off", "in_app", "email", "digest"] as const;

/** The two deliveries that leave the product, through the installation's own mail. */
const MAILED: readonly NotificationDelivery[] = ["email", "digest"];

const MAIL_GUIDE =
  "https://github.com/margince/margince/blob/main/docs/how-to/set-up-outbound-mail.md";

/**
 * What this class may be set to.
 *
 * Two classes narrow the four, and both mirror a refusal the server answers 422
 * for. Showing a choice that cannot be made is worse than omitting it: the
 * reader picks it, is refused, and learns nothing about why.
 *
 * `coach` may not be switched off — a colleague's words are not the product's
 * housekeeping to drop.
 *
 * `approval_pending`, `website_lead` and `meeting_booking` may be set to
 * `email`. They are the classes with a sending leg; offering the word elsewhere would promise mail
 * that was never going to arrive. `digest` reaches every class.
 *
 * With no mail on this installation, neither mailed choice is offered. The
 * stored and the drafted one stay listed. So the control still shows what the
 * row holds and what Save would write, even when mail goes away mid-draft.
 */
/** The classes the server mails one notice at a time. */
const MAILED_AS_THEY_LAND: readonly NotificationClass[] = [
  "approval_pending",
  "website_lead",
  "meeting_booking",
];

function choicesFor(
  notificationClass: NotificationClass,
  mailSends: boolean,
  kept: readonly NotificationDelivery[],
): readonly NotificationDelivery[] {
  return CHOICES.filter(
    (choice) =>
      !(choice === "off" && notificationClass === "coach") &&
      !(
        choice === "email" && !MAILED_AS_THEY_LAND.includes(notificationClass)
      ) &&
      (mailSends || !MAILED.includes(choice) || kept.includes(choice)),
  );
}

/** The heads the classes sit under, in the order the page reads them. */
const GROUPS = ["waiting", "leads", "updates"] as const;
type ClassGroup = (typeof GROUPS)[number];

const GROUP_TITLE: Readonly<Record<ClassGroup, MessageKey>> = {
  waiting: "notifications.group.waiting",
  leads: "notifications.group.leads",
  updates: "notifications.group.updates",
};

/**
 * Each class's head, label and the line naming what it carries, in reading
 * order. Keyed by the contract's enum, so a new class fails this map rather
 * than rendering a row with no words.
 */
type ClassCopy = { group: ClassGroup; label: MessageKey; help: MessageKey };

const CLASS_COPY: Readonly<Record<NotificationClass, ClassCopy>> = {
  approval_pending: {
    group: "waiting",
    label: "notifications.class.approval_pending.label",
    help: "notifications.class.approval_pending.help",
  },
  customer_chat: {
    group: "waiting",
    label: "notifications.class.customer_chat.label",
    help: "notifications.class.customer_chat.help",
  },
  coach: {
    group: "waiting",
    label: "notifications.class.coach.label",
    help: "notifications.class.coach.help",
  },
  website_lead: {
    group: "leads",
    label: "notifications.class.website_lead.label",
    help: "notifications.class.website_lead.help",
  },
  lead_sla: {
    group: "leads",
    label: "notifications.class.lead_sla.label",
    help: "notifications.class.lead_sla.help",
  },
  meeting_booking: {
    group: "leads",
    label: "notifications.class.meeting_booking.label",
    help: "notifications.class.meeting_booking.help",
  },
  project_health: {
    group: "updates",
    label: "notifications.class.project_health.label",
    help: "notifications.class.project_health.help",
  },
  system: {
    group: "updates",
    label: "notifications.class.system.label",
    help: "notifications.class.system.help",
  },
  automation: {
    group: "updates",
    label: "notifications.class.automation.label",
    help: "notifications.class.automation.help",
  },
  capture: {
    group: "updates",
    label: "notifications.class.capture.label",
    help: "notifications.class.capture.help",
  },
};

const CLASS_ORDER = Object.keys(CLASS_COPY);

/**
 * The server's rows under their heads, in reading order. A class this build
 * has no words for is left out. A newer server can name one, and a row with no
 * label offers nothing to decide.
 */
function groupedClasses(rows: readonly NotificationPreference[]): {
  group: ClassGroup;
  rows: { row: NotificationPreference; copy: ClassCopy }[];
}[] {
  const named = rows
    .flatMap((row) => {
      const copy = valueFor(CLASS_COPY, row.class, undefined);
      return copy === undefined ? [] : [{ row, copy }];
    })
    .sort(
      (a, b) =>
        CLASS_ORDER.indexOf(a.row.class) - CLASS_ORDER.indexOf(b.row.class),
    );
  return GROUPS.map((group) => ({
    group,
    rows: named.filter((entry) => entry.copy.group === group),
  })).filter((section) => section.rows.length > 0);
}

/** What each delivery is called, spelled out for the same reason. */
const DELIVERY_COPY: Readonly<Record<NotificationDelivery, MessageKey>> = {
  off: "notifications.delivery.off",
  in_app: "notifications.delivery.in_app",
  email: "notifications.delivery.email",
  digest: "notifications.delivery.digest",
};

/** The line a row adds about where its delivery actually lands, if any. */
function deliveryNote(
  delivery: NotificationDelivery,
  mailSends: boolean,
): MessageKey | undefined {
  if (!MAILED.includes(delivery)) return undefined;
  if (!mailSends) return "notifications.note.mailOff";
  return delivery === "digest" ? "notifications.note.onceADay" : undefined;
}

/**
 * The notifications page: what reaches the reader, the email summaries
 * `summaries` draws, and this browser's own answer. The summaries live in
 * another feature and need this page's mail answer, undefined until it comes.
 * `failed` says the read failed, so they wait on this panel's Retry.
 */
export function NotificationSettingsCard({
  summaries,
}: Readonly<{
  summaries?: (mailSends: boolean | undefined, failed: boolean) => ReactNode;
}>) {
  const t = useT();
  const preferences = useNotificationPreferences();
  // An older server sends no answer, and no answer is not "mail is off".
  const mailSends =
    preferences.data === undefined
      ? undefined
      : preferences.data.email_delivery_available !== false;

  return (
    <>
      <Panel title={t("notifications.title")}>
        {mailSends === false && (
          <PanelBody>
            <NoMailCallout />
          </PanelBody>
        )}
        <QueryStates
          query={preferences}
          pendingLabel={t("notifications.title")}
          pendingLines={10}
          failedLabel={t("notifications.loadSettingsFailed")}
        >
          {preferences.data && (
            <DeliveryChoices
              rows={preferences.data.items}
              mailSends={mailSends !== false}
            />
          )}
        </QueryStates>
      </Panel>
      {summaries?.(mailSends, mailSends === undefined && preferences.isError)}
      <Panel title={t("notifications.device.title")}>
        <SettingList bleed="settings">
          <BrowserNotificationsRow
            permission={useNotificationPermission()}
            onAllow={() => void requestNotificationPermission()}
          />
        </SettingList>
      </Panel>
    </>
  );
}

/** The callout covers the email summaries below too: one relay sends all of it. */
function NoMailCallout() {
  const t = useT();
  const isAdmin = useHoldsAdminRole();
  return (
    <Callout
      tone="warning"
      kind="standing"
      title={t("notifications.noMailTitle")}
      actions={
        isAdmin ? (
          <OffsiteLink href={MAIL_GUIDE}>
            {t("notifications.noMailGuide")}
          </OffsiteLink>
        ) : undefined
      }
    >
      {t("notifications.noMail")}
    </Callout>
  );
}

const BROWSER_STATE: Readonly<
  Record<BrowserNotificationPermission, MessageKey>
> = {
  default: "notifications.browser.default",
  granted: "notifications.browser.granted",
  denied: "notifications.browser.denied",
  unsupported: "notifications.browser.unsupported",
};

/**
 * Whether this browser shows a due task reminder as a notification. The
 * browser holds the answer and is its off switch, so nothing is saved here.
 * The ask happens on the click alone: a browser refuses one made on load.
 */
export function BrowserNotificationsRow({
  permission,
  onAllow,
}: Readonly<{
  permission: BrowserNotificationPermission;
  onAllow: () => void;
}>) {
  const t = useT();
  return (
    <SettingRow
      label={t("notifications.browser.label")}
      description={t(BROWSER_STATE[permission])}
      testId="notification-browser"
      control={(control) =>
        permission === "default" ? (
          // Named by its own word, so the row's label stays the row's.
          <Button
            id={control.id}
            aria-describedby={control["aria-describedby"]}
            onClick={onAllow}
          >
            {t("notifications.browser.allow")}
          </Button>
        ) : null
      }
    />
  );
}

type Picks = Partial<Record<NotificationClass, NotificationDelivery>>;

function DeliveryChoices({
  rows,
  mailSends,
}: Readonly<{ rows: readonly NotificationPreference[]; mailSends: boolean }>) {
  const t = useT();
  const save = useSaveNotificationPreference();
  const [picks, setPicks] = useState<Picks>({});
  // The class the server refused: its row names the notice, and the bar still
  // carries the one summary error.
  const [refused, setRefused] = useState<{
    class: NotificationClass;
    error: unknown;
  } | null>(null);
  const refusalId = useId();
  const changed = rows.filter(
    (row) =>
      picks[row.class] !== undefined && picks[row.class] !== row.delivery,
  );
  useSaveDraft({
    dirty: changed.length > 0,
    // One class per write, in turn, because the endpoint takes one. A refusal
    // stops the rest, so the bar's error belongs to the row still drafted.
    save: async () => {
      setRefused(null);
      for (const row of changed) {
        const delivery = picks[row.class];
        if (delivery === undefined) continue;
        try {
          await save.mutateAsync({ class: row.class, delivery });
        } catch (error) {
          setRefused({ class: row.class, error });
          throw error;
        }
        setPicks((held) => {
          const rest = { ...held };
          delete rest[row.class];
          return rest;
        });
      }
    },
    discard: () => {
      save.reset();
      setRefused(null);
      setPicks({});
    },
  });
  return (
    <>
      {groupedClasses(rows).map((section) => (
        <Fragment key={section.group}>
          <PanelGroupHead title={t(GROUP_TITLE[section.group])} level="h3" />
          <SettingList bleed="settings" measure="even">
            {section.rows.map(({ row, copy }) => (
              <DeliveryRow
                key={row.class}
                row={row}
                copy={copy}
                delivery={picks[row.class] ?? row.delivery}
                mailSends={mailSends}
                onPick={(delivery) => {
                  setRefused(null);
                  setPicks((held) => ({ ...held, [row.class]: delivery }));
                }}
                refusedBy={refused?.class === row.class ? refusalId : undefined}
              />
            ))}
          </SettingList>
        </Fragment>
      ))}
      {/* The title names the row the server refused: ten rows share one
          notice under them. */}
      <PanelNotices
        refused={
          refused === null
            ? undefined
            : {
                title: t("notifications.saveFailedFor", {
                  setting: t(
                    valueFor(CLASS_COPY, refused.class, undefined)?.label ??
                      UNKNOWN_VALUE_LABEL,
                  ),
                }),
                error: refused.error,
                id: refusalId,
              }
        }
      />
    </>
  );
}

function DeliveryRow({
  row,
  copy,
  delivery,
  mailSends,
  onPick,
  refusedBy,
}: Readonly<{
  row: NotificationPreference;
  copy: ClassCopy;
  /** The drafted choice, or the stored one while the row is untouched. */
  delivery: NotificationDelivery;
  mailSends: boolean;
  onPick: (delivery: NotificationDelivery) => void;
  refusedBy?: string;
}>) {
  const t = useT();
  const offered = choicesFor(row.class, mailSends, [row.delivery, delivery]);
  const { label, help } = copy;
  const note = deliveryNote(delivery, mailSends);
  const description = (
    <>
      <div>{t(help)}</div>
      {note && <div>{t(note)}</div>}
    </>
  );
  // Not a dropdown of one: a list with nothing else in it reads as a choice
  // the reader can make.
  if (offered.length === 1) {
    return (
      <SettingRow
        label={t(label)}
        description={description}
        testId={`notification-delivery-${row.class}`}
        value={t(labelFor(DELIVERY_COPY, delivery))}
        control={null}
      />
    );
  }
  return (
    <SettingRow
      label={t(label)}
      description={description}
      testId={`notification-delivery-${row.class}`}
      control={(control) => (
        <Select
          {...control}
          aria-describedby={describedByIds(
            control["aria-describedby"],
            refusedBy,
          )}
          className="settingrow-measure"
          // A row the seat has never decided sits on the standing default the server
          // reports, not on a blank or an invented "Default" option. The control shows
          // what happens today, and saving a pick turns a default into a decision.
          value={delivery}
          onChange={(next) => {
            // Narrowed through the same list the options are built from, so nothing is
            // drafted that the control was never offering. The coach row can no more send
            // `off` than it can show it.
            const picked = offered.find((choice) => choice === next);
            if (picked) {
              onPick(picked);
            }
          }}
          options={offered.map((choice) => ({
            value: choice,
            label: t(labelFor(DELIVERY_COPY, choice)),
          }))}
        />
      )}
    />
  );
}

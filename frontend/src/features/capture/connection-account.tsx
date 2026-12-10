// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, FileText, Mail, Send } from "lucide-react";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { MenuGroup } from "../../design-system/overflowmenu";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderRow } from "../../design-system/providerrow";
import { Chip } from "../../design-system/readings";
import { SettingList } from "../../design-system/settingrow";
import {
  ACCOUNT_NAME,
  type ConnectionAccount,
  isMailbox,
} from "../../format/connectorprovider";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { isLiveRun } from "../../lib/backfill-run";
import {
  type ImportWindow,
  isOAuthConnectProvider,
  notConfiguredProvider,
  useConnectAccount,
} from "../../lib/connect-account";
import { connectInputFor } from "../../lib/connect-flow-draft";
import {
  accountHealth,
  healthBadge,
  holdsSendGrant,
  needsReconnect,
  serviceReason,
} from "../../lib/connector-status";
import { mailboxParams } from "../../lib/connectors";
import { problemMessageOf, throwProblem } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { ImportPastEmailDialog } from "./backfill";
import { type BringsInChange, BringsInDialog } from "./connection-bringsin";
import { AccountServices } from "./connection-service";
import { AccountSettings } from "./connection-settings";
import {
  NotesStopConfirm,
  type PendingStop,
  StopConfirm,
  servicesOf,
  vendorOfAccount,
} from "./connection-stop";
import { HistoryBaselineRow } from "./connectors.historybaseline";
import "./connectors.css";

// One account on Connections: Google, Microsoft 365, an IMAP mailbox or the
// test mailbox. Its row says how the account is doing as a whole. When a service
// broke, it gives the reason in one line and the Reconnect that mends it. The
// services under it each carry one badge; the overflow holds the other verbs.

type CaptureConnection = components["schemas"]["CaptureConnection"];
type Provider = CaptureConnection["provider"];

/** The services the account still holds, broken or not. */
function liveServices(account: ConnectionAccount): CaptureConnection[] {
  return [account.mail, account.calendar, account.notes].filter(
    (service): service is CaptureConnection =>
      service !== null && service.status !== "disconnected",
  );
}

/** Why the account needs someone, in its first broken service's words, and
 *  whether a new consent mends it. The test mailbox has no consent to ask for. */
function accountAlert(account: ConnectionAccount) {
  const held = liveServices(account);
  return {
    reasonKey: held.map(serviceReason).find((key) => key !== null) ?? null,
    offerReconnect: account.key !== "test_mailbox" && held.some(needsReconnect),
  };
}

/** The account's connected services, split into the mailbox the settings
 *  block is about and the services without mail beside it. */
function settingsSplit(account: ConnectionAccount) {
  const live = [account.mail, account.calendar].filter(
    (service): service is CaptureConnection =>
      service !== null && service.status === "connected",
  );
  return {
    mailbox: live.find((service) => isMailbox(service.provider)) ?? null,
    others: live.filter((service) => !isMailbox(service.provider)),
  };
}

/** Whether the account's row offers Reconnect as its visible verb. */
export function offersReconnect(account: ConnectionAccount): boolean {
  return accountAlert(account).offerReconnect;
}

/** The account's connect, reconnect and service-change verbs, and the dialogs
 *  they open. */
function useAccountActions(
  account: ConnectionAccount,
  onImapReconnect: () => void,
) {
  const connect = useConnectAccount();
  const [bringsInOpen, setBringsInOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  // The dialog opened from the account menu's PST item starts on its file step.
  const [importFile, setImportFile] = useState(false);
  const [stop, setStop] = useState<PendingStop | null>(null);
  const [notesStop, setNotesStop] = useState(false);
  const vendor = vendorOfAccount(account);
  const present = servicesOf(account);

  // A Reconnect names the row it repairs, so a consent for another account is
  // refused rather than taking this mailbox's place.
  const reconnect = (provider: Provider, reconnects?: string) => {
    if (isOAuthConnectProvider(provider)) {
      connect.mutate({ provider, returnTo: "settings", reconnects });
    } else if (provider === "imap") {
      onImapReconnect();
    }
  };
  // The account's own Reconnect asks again for everything it holds: the mail
  // consent with its calendar chained after, or the one service alone. Meeting
  // notes have their own consent, asked when they alone are broken.
  const reconnectAccount = () => {
    const notesAlone =
      account.notes !== null &&
      needsReconnect(account.notes) &&
      ![account.mail, account.calendar].some(
        (service) => service !== null && needsReconnect(service),
      );
    if (notesAlone && account.notes) {
      reconnect(account.notes.provider, account.notes.id);
      return;
    }
    const input = vendor ? connectInputFor(vendor, present, "none") : null;
    const repaired = [account.mail, account.calendar].find(
      (service) => service?.provider === input?.provider,
    );
    if (input) connect.mutate({ ...input, reconnects: repaired?.id });
    else if (account.mail) reconnect(account.mail.provider, account.mail.id);
  };
  const changeServices = (change: BringsInChange) => {
    const added =
      vendor && change.added.length > 0
        ? connectInputFor(vendor, change.added, "none")
        : null;
    if (change.removed.length > 0) {
      setBringsInOpen(false);
      setStop({ services: change.removed, afterwards: added });
    } else if (added) {
      connect.mutate(added);
    }
  };
  return {
    connect,
    reconnect,
    reconnectAccount,
    changeServices,
    bringsIn: { open: bringsInOpen, set: setBringsInOpen },
    importing: {
      open: importOpen,
      file: importFile,
      set: (open: boolean) => {
        setImportFile(false);
        setImportOpen(open);
      },
      openFile: () => {
        setImportFile(true);
        setImportOpen(true);
      },
    },
    stop: { pending: stop, set: setStop },
    notesStop: { open: notesStop, set: setNotesStop },
    stopAll: () =>
      present.length === 0 && account.notes
        ? setNotesStop(true)
        : setStop({ services: present, afterwards: null }),
  };
}

type AccountActions = ReturnType<typeof useAccountActions>;

export function ConnectionAccountRow({
  account,
  heldWindow,
  onImapReconnect,
  reconnectPrimary = true,
  canConnect = true,
  offerDefaultSender = false,
}: Readonly<{
  account: ConnectionAccount;
  /** A past-email window asked for at connect and held for the reader. */
  heldWindow: ImportWindow | null;
  onImapReconnect: () => void;
  /** False for every broken account after the first in one panel, so the
   *  panel keeps one primary verb. */
  reconnectPrimary?: boolean;
  /** False when the reader's role or seat cannot capture: the server
   *  refuses every connect, reconnect and import, so none is offered. */
  canConnect?: boolean;
  /** True when the reader holds more than one mailbox that can send, so which
   *  one new mail goes out from is a choice. */
  offerDefaultSender?: boolean;
}>) {
  const t = useT();
  const { mail, calendar, notes } = account;
  const vendor = vendorOfAccount(account);
  const name = t(ACCOUNT_NAME[account.key]);
  const label =
    mail?.account_label ??
    calendar?.account_label ??
    notes?.account_label ??
    undefined;
  const actions = useAccountActions(account, onImapReconnect);
  const { connect } = actions;
  const health = healthBadge(accountHealth(account));
  const alert = accountAlert(account);
  const reasonKey = alert.reasonKey;
  const offerReconnect = canConnect && alert.offerReconnect;
  const setDefaultSender = useSetDefaultSender();
  const useForNewMail =
    offerDefaultSender && mail && !mail.default_sender && holdsSendGrant(mail)
      ? () => setDefaultSender.mutate(mail)
      : undefined;

  return (
    <ProviderRow
      mark={vendor ? <ProviderMark providerKey={vendor} /> : <Mail />}
      name={name}
      headingLevel="h3"
      status={{ tone: health.tone, label: t(health.label), live: health.live }}
      account={label}
      facts={<AccountFacts account={account} />}
      reason={reasonKey ? t(reasonKey) : undefined}
      action={
        offerReconnect ? (
          <Button
            variant={reconnectPrimary ? "primary" : undefined}
            pending={connect.isPending}
            onClick={actions.reconnectAccount}
          >
            {t("connectors.reconnect")}
          </Button>
        ) : undefined
      }
      menu={
        <AccountMenu
          account={account}
          name={name}
          canConnect={canConnect}
          reconnectInMenu={!offerReconnect}
          onBringsIn={() => actions.bringsIn.set(true)}
          onImport={() => actions.importing.set(true)}
          onImportFile={actions.importing.openFile}
          onReconnect={actions.reconnectAccount}
          onUseForNewMail={useForNewMail}
          onDisconnect={actions.stopAll}
        />
      }
    >
      <AccountServices
        account={account}
        vendor={vendor}
        label={t("connectors.svc.list", { account: name })}
        heldWindow={heldWindow}
        connectPendingFor={
          connect.isPending ? connect.variables?.provider : undefined
        }
        onConnect={canConnect ? actions.reconnect : null}
        onImport={() => actions.importing.set(true)}
        onStopNotes={() => actions.notesStop.set(true)}
      />
      {!actions.bringsIn.open && (
        <ConnectRefusal connect={connect} name={name} />
      )}
      <AccountSettings
        {...settingsSplit(account)}
        accountName={label ?? name}
      />
      <AccountDialogs
        account={account}
        title={label ?? name}
        vendorName={name}
        actions={actions}
      />
    </ProviderRow>
  );
}

/** The dialogs an account's verbs open: import older mail, change what it
 *  brings in, and the one disconnect confirm. */
function AccountDialogs({
  account,
  title,
  vendorName,
  actions,
}: Readonly<{
  account: ConnectionAccount;
  title: string;
  vendorName: string;
  actions: AccountActions;
}>) {
  const { connect, bringsIn, importing, stop, notesStop } = actions;
  const vendor = vendorOfAccount(account);
  const mail = account.mail;
  return (
    <>
      {vendor && mail && (
        <ImportPastEmailDialog
          provider={mail.provider}
          connectionId={mail.id}
          initial={mail.backfill}
          baseline={
            <SettingList testId={`connector-${mail.provider}-import-baseline`}>
              <HistoryBaselineRow conn={mail} />
            </SettingList>
          }
          fileFirst={importing.file}
          open={importing.open}
          onClose={() => importing.set(false)}
        />
      )}
      {vendor && (
        <BringsInDialog
          open={bringsIn.open}
          onClose={() => {
            connect.reset();
            bringsIn.set(false);
          }}
          accountName={title}
          vendorName={vendorName}
          present={servicesOf(account)}
          pending={connect.isPending}
          error={connect.error}
          onSave={actions.changeServices}
        />
      )}
      <NotesStopConfirm
        notes={account.notes}
        open={notesStop.open}
        onClose={() => notesStop.set(false)}
      />
      <StopConfirm
        account={account}
        title={title}
        stop={stop.pending}
        onClose={() => stop.set(null)}
        onStopped={(afterwards) => {
          stop.set(null);
          if (afterwards) connect.mutate(afterwards);
        }}
      />
    </>
  );
}

/** The verbs about the account as a whole. */
function AccountMenu({
  account,
  name,
  canConnect,
  reconnectInMenu,
  onBringsIn,
  onImport,
  onImportFile,
  onReconnect,
  onUseForNewMail,
  onDisconnect,
}: Readonly<{
  account: ConnectionAccount;
  name: string;
  canConnect: boolean;
  /** False while Reconnect is the row's visible verb, so it is not offered twice. */
  reconnectInMenu: boolean;
  onBringsIn: () => void;
  onImport: () => void;
  onImportFile: () => void;
  onReconnect: () => void;
  /** Absent unless this mailbox can become the one new mail goes out from. */
  onUseForNewMail?: () => void;
  onDisconnect: () => void;
}>) {
  const t = useT();
  const vendor = vendorOfAccount(account);
  const mail = account.mail;
  return (
    <OverflowMenu
      label={t("connectors.account.menu", { account: name })}
      glyphs="action"
    >
      <MenuGroup>
        {canConnect && vendor && (
          <Button action="changeAreas" onClick={onBringsIn}>
            {t("connectors.menu.bringsIn")}
          </Button>
        )}
        {canConnect && vendor && mail && !isLiveRun(mail.backfill?.state) && (
          <Button action="importActivities" onClick={onImport}>
            {t("connectors.menu.importOlder")}
          </Button>
        )}
        {canConnect &&
          vendor &&
          mail?.provider === "graph" &&
          !isLiveRun(mail.backfill?.state) && (
            <Button action="importActivities" onClick={onImportFile}>
              {t("backfill.pstCta")}
            </Button>
          )}
        {canConnect && account.key !== "test_mailbox" && reconnectInMenu && (
          <Button action="reconnect" onClick={onReconnect}>
            {t("connectors.reconnect")}
          </Button>
        )}
        {onUseForNewMail && (
          <Button action="send" onClick={onUseForNewMail}>
            {t("connectors.menu.useForNewMail")}
          </Button>
        )}
      </MenuGroup>
      <MenuGroup>
        <Button action="disconnect" variant="danger" onClick={onDisconnect}>
          {t("connectors.disconnect")}
        </Button>
      </MenuGroup>
    </OverflowMenu>
  );
}

/** What the account brings in, and since when. */
function AccountFacts({ account }: Readonly<{ account: ConnectionAccount }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const { mail, calendar, notes } = account;
  const createdAt = [mail?.created_at, calendar?.created_at, notes?.created_at]
    .filter((at): at is string => typeof at === "string")
    .sort((a, b) => Date.parse(a) - Date.parse(b))[0];
  return (
    <>
      {mail && (
        <Chip icon={Mail} dense>
          {t("connectors.bringsMail")}
        </Chip>
      )}
      {calendar && (
        <Chip icon={CalendarDays} dense>
          {t("connectors.bringsCalendar")}
        </Chip>
      )}
      {notes && (
        <Chip icon={FileText} dense>
          {t("connectors.bringsNotes")}
        </Chip>
      )}
      {mail && holdsSendGrant(mail) && (
        <Chip icon={Send} dense>
          {t("connectors.bringsSend")}
        </Chip>
      )}
      {mail?.default_sender && (
        <Chip icon={Send} dense>
          {t("connectors.defaultSender")}
        </Chip>
      )}
      {createdAt && (
        <span>
          {t("connectors.account.connectedOn", {
            date: formatDateTime(createdAt, locale, readerZone),
          })}
        </span>
      )}
    </>
  );
}

/** Why the last connect pressed on this account did not leave for the vendor. */
function ConnectRefusal({
  connect,
  name,
}: Readonly<{ connect: ReturnType<typeof useConnectAccount>; name: string }>) {
  const t = useT();
  if (notConfiguredProvider(connect.data)) {
    return (
      <ErrorLine>
        {t("connectors.providerNotConfigured", { provider: name })}
      </ErrorLine>
    );
  }
  return connect.isError ? (
    <ErrorLine>{problemMessageOf(connect.error, t)}</ErrorLine>
  ) : null;
}

/** Marks one mailbox the one the reader's new mail goes out from. */
function useSetDefaultSender() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (mail: CaptureConnection) => {
      const { error } = await api.PUT("/connectors/{provider}/mail-posture", {
        params: mailboxParams(mail),
        body: { default_sender: true, apply_to_history: false },
      });
      if (error) {
        throwProblem(error);
      }
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["connectors"] }),
  });
}

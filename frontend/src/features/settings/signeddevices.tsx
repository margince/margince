// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useRef, useState } from "react";
import { Badge, Button } from "../../design-system/atoms";
import {
  DataTable,
  type DataTableColumn,
  type DataTableDetail,
} from "../../design-system/datatable";
import { ErrorLine } from "../../design-system/errorline";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { Panel, PanelBody, usePanelTitle } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { pointerPressed } from "../../design-system/toastfocus";
import { formatDateTime, formatNumber } from "../../format/format";
import { formatRelativeTime } from "../../format/relativetime";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { problemMessageOf } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { deviceLabel } from "./devicelabel";
import {
  type MySession,
  useEndSessions,
  useMySessions,
} from "./signeddevices.queries";

function nameOf(session: MySession, t: Translator): string {
  const { browser, system } = deviceLabel(session.user_agent);
  if (browser && system)
    return t("account.devicesBrowserOn", { browser, system });
  return browser ?? system ?? t("account.devicesUnknown");
}

type DeviceRow = Readonly<{
  key: string;
  name: string;
  sessions: readonly [MySession, ...MySession[]];
}>;

// This session stands apart from every group: another one with the same browser
// and system may be another machine. The Sign out row above ends it.
function rowsOf(sessions: readonly MySession[], t: Translator): DeviceRow[] {
  const byName = new Map<string, [MySession, ...MySession[]]>();
  for (const session of othersOf(sessions)) {
    const name = nameOf(session, t);
    const group = byName.get(name);
    if (group) group.push(session);
    else byName.set(name, [session]);
  }
  return [
    ...sessions
      .filter((session) => session.current)
      .map(
        (session): DeviceRow => ({
          key: session.id,
          name: nameOf(session, t),
          sessions: [session],
        }),
      ),
    ...[...byName].map(([name, grouped]) => ({
      key: name,
      name,
      sessions: grouped,
    })),
  ];
}

function othersOf(sessions: readonly MySession[]): readonly MySession[] {
  return sessions.filter((session) => !session.current);
}

const isGroup = (row: DeviceRow) => row.sessions.length > 1;

type End = ReturnType<typeof useEndSessions>;

export function SignedInDevicesPanel() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const sessions = useMySessions();
  const end = useEndSessions();
  // A failed refetch keeps `data` while the gate hides the rows it held.
  const others = sessions.isError ? [] : othersOf(sessions.data ?? []);
  return (
    <Panel
      title={t("account.devicesCard")}
      titleAction={
        others.length > 0 && (
          <SignOutButton end={end} from="others" sessions={others}>
            {t("account.devicesSignOutOthers")}
          </SignOutButton>
        )
      }
    >
      <QueryGate query={sessions} pendingLabel={t("account.devicesCard")}>
        {(all) => <DeviceTable rows={rowsOf(all, t)} end={end} />}
      </QueryGate>
      {(end.isError || (end.data ?? 0) > 0) && (
        <PanelBody>
          <ErrorLine>
            {end.isError
              ? problemMessageOf(end.error, t)
              : plural("account.devicesFailed", end.data ?? 0, {
                  count: formatNumber(end.data ?? 0, locale),
                })}
          </ErrorLine>
        </PanelBody>
      )}
    </Panel>
  );
}

function DeviceTable({ rows, end }: Readonly<{ rows: DeviceRow[]; end: End }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const times = useSessionTimes();
  const columns: DataTableColumn<DeviceRow>[] = [
    {
      key: "device",
      header: t("account.devicesColDevice"),
      fold: "title",
      render: (row) => row.name,
    },
    {
      key: "signedIn",
      header: t("account.devicesColSignedIn"),
      render: (row) =>
        isGroup(row)
          ? plural("account.devicesCount", row.sessions.length, {
              count: formatNumber(row.sessions.length, locale),
            })
          : times.signedIn(row.sessions[0]),
      folded: (row) =>
        isGroup(row) ? undefined : times.signedInWords(row.sessions[0]),
    },
    {
      key: "lastActive",
      header: t("account.devicesColLastActive"),
      grow: true,
      render: (row) => times.lastActive(row.sessions[0]),
      folded: (row) => times.lastActiveWords(row.sessions[0]),
    },
    {
      key: "verb",
      header: t("table.actions"),
      headerHidden: true,
      fold: "end",
      render: (row) => <RowVerb row={row} end={end} />,
    },
  ];
  const detail: DataTableDetail<DeviceRow> = {
    header: t("account.devicesColSignIns"),
    toggleLabel: (row) => t("account.devicesSignInsOf", { device: row.name }),
    has: isGroup,
    render: (row) => <SignInsTable row={row} end={end} />,
  };
  return (
    <DataTable
      bleed
      fold
      label={t("account.devicesCard")}
      columns={columns}
      rows={rows}
      rowKey={(row) => row.key}
      // Without a group, a column with no chevron would hold the verbs off the edge.
      detail={rows.some(isGroup) ? detail : undefined}
    />
  );
}

function RowVerb({ row, end }: Readonly<{ row: DeviceRow; end: End }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [first] = row.sessions;
  if (first.current) return <Badge>{t("account.devicesThisOne")}</Badge>;
  if (!isGroup(row)) return <SignOutOne end={end} session={first} />;
  const count = formatNumber(row.sessions.length, locale);
  return (
    <SignOutButton
      end={end}
      from={row.key}
      sessions={row.sessions}
      label={plural("account.devicesSignOutAllNamed", row.sessions.length, {
        count,
        device: row.name,
      })}
    >
      {plural("account.devicesSignOutAll", row.sessions.length, { count })}
    </SignOutButton>
  );
}

function SignInsTable({ row, end }: Readonly<{ row: DeviceRow; end: End }>) {
  const t = useT();
  const times = useSessionTimes();
  const columns: DataTableColumn<MySession>[] = [
    {
      key: "signedIn",
      header: t("account.devicesColSignedIn"),
      fold: "title",
      render: times.signedIn,
      folded: times.signedInWords,
    },
    {
      key: "lastActive",
      header: t("account.devicesColLastActive"),
      grow: true,
      render: times.lastActive,
      folded: times.lastActiveWords,
    },
    {
      key: "verb",
      header: t("table.actions"),
      headerHidden: true,
      fold: "end",
      render: (session) => <SignOutOne end={end} session={session} />,
    },
  ];
  return (
    <DataTable
      fold
      label={t("account.devicesSignInsOf", { device: row.name })}
      columns={columns}
      rows={[...row.sessions]}
      rowKey={(session) => session.id}
    />
  );
}

/** A session's two times, bare under a heading and in words without one. */
function useSessionTimes() {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const signedIn = (session: MySession) =>
    formatDateTime(session.signed_in_at, locale, zone);
  const lastActive = (session: MySession) =>
    formatRelativeTime(session.last_active_at, locale);
  return {
    signedIn,
    lastActive,
    signedInWords: (session: MySession) =>
      t("account.devicesSignedIn", { signedIn: signedIn(session) }),
    lastActiveWords: (session: MySession) =>
      t("account.devicesLastActive", { lastActive: lastActive(session) }),
  };
}

function SignOutOne({
  session,
  end,
}: Readonly<{ session: MySession; end: End }>) {
  const t = useT();
  const times = useSessionTimes();
  return (
    <SignOutButton
      end={end}
      from={session.id}
      sessions={[session]}
      label={t("account.devicesSignOutNamed", {
        device: nameOf(session, t),
        signedIn: times.signedIn(session),
      })}
    >
      {t("account.devicesSignOut")}
    </SignOutButton>
  );
}

function SignOutButton({
  end,
  from,
  sessions,
  label,
  children,
}: Readonly<{
  end: End;
  from: string;
  sessions: readonly MySession[];
  label?: string;
  children: ReactNode;
}>) {
  const button = useRef<HTMLButtonElement>(null);
  const [byPointer, setByPointer] = useState(false);
  // A title scrolled into view under a pointer would move the list away.
  useFocusHandoff(button, usePanelTitle(), { preventScroll: byPointer });
  const pressed = end.isPending && end.variables.from === from;
  return (
    <Button
      ref={button}
      variant="ghost"
      aria-label={label}
      pending={pressed}
      waiting={end.isPending && !pressed}
      onClick={(event) => {
        setByPointer(pointerPressed(event));
        end.mutate({ sessionIds: sessions.map(({ id }) => id), from });
      }}
    >
      {children}
    </Button>
  );
}

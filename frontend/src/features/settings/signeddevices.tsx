// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useRef, useState } from "react";
import { Badge, Button } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { Panel, PanelBody, usePanelTitle } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { SettingList, SettingRow } from "../../design-system/settingrow";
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

type DeviceGroup = Readonly<{
  name: string;
  sessions: readonly [MySession, ...MySession[]];
}>;

function groupsOf(
  sessions: readonly MySession[],
  t: Translator,
): readonly DeviceGroup[] {
  const byName = new Map<string, [MySession, ...MySession[]]>();
  for (const session of sessions) {
    const name = nameOf(session, t);
    const group = byName.get(name);
    if (group) group.push(session);
    else byName.set(name, [session]);
  }
  return [...byName].map(([name, grouped]) => ({ name, sessions: grouped }));
}

type End = ReturnType<typeof useEndSessions>;

// This session stands apart from every group: another one with the same browser
// and system may be another machine. The Sign out row above ends it.
export function SignedInDevicesPanel() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const sessions = useMySessions();
  const end = useEndSessions();
  return (
    <Panel title={t("account.devicesCard")}>
      <QueryGate query={sessions} pendingLabel={t("account.devicesCard")}>
        {(all) => {
          const others = all.filter((session) => !session.current);
          return (
            <SettingList bleed="records">
              {all
                .filter((session) => session.current)
                .map((session) => (
                  <SessionRow
                    key={session.id}
                    session={session}
                    control={<Badge>{t("account.devicesThisOne")}</Badge>}
                  />
                ))}
              {others.length > 0 && (
                <SettingRow
                  label={t("account.devicesOthers")}
                  description={t("account.devicesOthersHelp")}
                  control={
                    <SignOutButton end={end} from="others" sessions={others}>
                      {t("account.devicesSignOutOthers")}
                    </SignOutButton>
                  }
                />
              )}
              {groupsOf(others, t).map(({ name, sessions: grouped }) =>
                grouped.length === 1 ? (
                  <SessionRow
                    key={name}
                    session={grouped[0]}
                    control={<SignOutOne end={end} session={grouped[0]} />}
                  />
                ) : (
                  <SessionGroup
                    key={name}
                    name={name}
                    sessions={grouped}
                    end={end}
                  />
                ),
              )}
            </SettingList>
          );
        }}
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

function SessionRow({
  session,
  control,
}: Readonly<{ session: MySession; control: ReactNode }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <SettingRow
      label={nameOf(session, t)}
      description={t("account.devicesWhen", {
        signedIn: formatDateTime(session.signed_in_at, locale, zone),
        lastActive: formatRelativeTime(session.last_active_at, locale),
      })}
      control={control}
    />
  );
}

function SessionGroup({
  name,
  sessions,
  end,
}: Readonly<DeviceGroup & { end: End }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const count = formatNumber(sessions.length, locale);
  return (
    <Disclosure
      summary={name}
      caption={plural("account.devicesGroupWhen", sessions.length, {
        count,
        lastActive: formatRelativeTime(sessions[0].last_active_at, locale),
      })}
      action={
        <SignOutButton
          end={end}
          from={name}
          sessions={sessions}
          label={plural("account.devicesSignOutAllNamed", sessions.length, {
            count,
            device: name,
          })}
        >
          {plural("account.devicesSignOutAll", sessions.length, { count })}
        </SignOutButton>
      }
    >
      <SettingList>
        {sessions.map((session) => (
          <SettingRow
            key={session.id}
            label={t("account.devicesSignedIn", {
              signedIn: formatDateTime(session.signed_in_at, locale, zone),
            })}
            description={t("account.devicesLastActive", {
              lastActive: formatRelativeTime(session.last_active_at, locale),
            })}
            control={<SignOutOne end={end} session={session} />}
          />
        ))}
      </SettingList>
    </Disclosure>
  );
}

function SignOutOne({
  session,
  end,
}: Readonly<{ session: MySession; end: End }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <SignOutButton
      end={end}
      from={session.id}
      sessions={[session]}
      label={t("account.devicesSignOutNamed", {
        device: nameOf(session, t),
        signedIn: formatDateTime(session.signed_in_at, locale, zone),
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

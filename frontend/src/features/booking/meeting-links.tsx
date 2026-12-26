// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef, useState } from "react";
import type { components } from "../../api/schema";
import { Button, EmptyState, OverflowMenu } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { CellStack } from "../../design-system/cellstack";
import { CopyAction } from "../../design-system/clipboardcopy";
import { DataTable } from "../../design-system/datatable";
import { ErrorLine } from "../../design-system/errorline";
import { Copy } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { StatusBadge, type StatusKind } from "../../design-system/statusbadge";
import { Switch } from "../../design-system/switch";
import { formatNumber, identifierNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { PROVIDER_VIDEO_APP, VIDEO_APP_NAME } from "../../lib/booking-video";
import {
  useCopyBookingLink,
  useMarkBookingShared,
} from "../../lib/bookinglinkcopy";
import { navigate } from "../../lib/router";
import {
  bookingPagePaused,
  usePatchSchedulingProfile,
} from "../../lib/scheduling-profile-query";
import {
  type CalendarStanding,
  calendarName,
  needsAttention,
  useCalendarConnect,
  useCalendarStanding,
} from "./booking-calendar-state";
import { AVAILABILITY_ID } from "./meeting-availability";
import { ConnectRefusal } from "./meeting-calendar";
import {
  MeetingLinkDrawer,
  ReplaceAddressConfirm,
  videoOf,
} from "./meeting-link-drawer";
import "./meeting-cards.css";

type Profile = components["schemas"]["SchedulingProfile"];
type CaptureConnection = components["schemas"]["CaptureConnection"];

// Why Accept bookings cannot be turned on yet. Turning it off is never refused:
// pausing is the way out of every broken state below.
const ENABLE_REFUSAL: Partial<Record<CalendarStanding, MessageKey>> = {
  none: "scheduling.acceptNeedsCalendar",
  unsaved: "scheduling.acceptNeedsChoice",
  expired: "scheduling.acceptNeedsReconnect",
  readOnly: "scheduling.acceptNeedsReconnect",
};

/**
 * The host's booking link: whether it takes bookings, the link itself and the
 * verbs on it. One row today, because a host has one booking page; the table
 * is the shape several links will grow into.
 */
export function BookingLinksCard({ profile }: Readonly<{ profile: Profile }>) {
  const t = useT();
  const { standing, connection } = useCalendarStanding(profile);
  const attention = needsAttention(profile, standing);
  const write = usePatchSchedulingProfile();
  const [editing, setEditing] = useState(false);
  const [replacing, setReplacing] = useState(false);
  const toHours = useRef(false);
  const refusal = profile.enabled ? undefined : ENABLE_REFUSAL[standing];
  // Paused is the server's word for what every guest sees, the same rule the
  // account menu and the guest page read. A switched-on page shows it as a
  // warning, because the host did not choose it.
  const paused = bookingPagePaused(profile) || attention;
  const status: Readonly<{ kind: StatusKind; key: MessageKey }> = paused
    ? {
        kind: profile.enabled ? "attention" : "neutral",
        key: "scheduling.status.paused",
      }
    : { kind: "done", key: "scheduling.active" };
  return (
    <Panel
      title={t("scheduling.linksTitle")}
      titleAction={<StatusBadge kind={status.kind} label={t(status.key)} />}
      footer={
        <span className="t-caption">{t("scheduling.personalLinksFoot")}</span>
      }
    >
      <PanelBody className="form-stack">
        {attention && (
          <NoInvitationsCallout
            standing={standing}
            connection={connection}
            pausing={write.isPending}
            onPause={() => write.mutate({ enabled: false })}
          />
        )}
        <SettingList>
          <SettingRow
            label={t("scheduling.acceptBookings")}
            description={t(refusal ?? "scheduling.acceptBookingsHelp")}
            control={(control) => (
              <Switch
                label={t("scheduling.acceptBookings")}
                labelHidden
                describedBy={control["aria-describedby"]}
                checked={profile.enabled}
                disabled={refusal !== undefined || standing === "loading"}
                pending={write.isPending}
                onChange={(enabled) => write.mutate({ enabled })}
              />
            )}
          />
        </SettingList>
        <ErrorLine error={write.error} />
      </PanelBody>
      {profile.slug ? (
        <DataTable
          bleed
          fold
          label={t("scheduling.linksTitle")}
          rows={[profile]}
          rowKey={(row) => row.slug ?? ""}
          columns={[
            {
              key: "link",
              header: t("scheduling.col.link"),
              grow: true,
              fold: "title",
              render: (row) => (
                <LinkCell profile={row} main={bookingLengths(row).length > 1} />
              ),
            },
            {
              key: "length",
              header: t("scheduling.col.length"),
              render: (row) => <LengthCell profile={row} />,
            },
            {
              key: "video",
              header: t("scheduling.videoCall"),
              render: (row) => videoText(t, row),
            },
            {
              key: "status",
              header: t("scheduling.col.status"),
              render: () => <RowStatus status={status} />,
            },
            {
              key: "actions",
              header: t("scheduling.col.actions"),
              headerHidden: true,
              align: "end",
              fold: "trail",
              render: (row) => (
                <LinkActions
                  profile={row}
                  onEdit={() => {
                    toHours.current = false;
                    setEditing(true);
                  }}
                  onReplace={() => setReplacing(true)}
                />
              ),
            },
          ]}
        />
      ) : (
        <PanelBody>
          <EmptyState
            title={t("scheduling.noLinkYet")}
            action={
              <Button
                variant="primary"
                pending={write.isPending}
                onClick={() => write.mutate({ enabled: false })}
              >
                {t("scheduling.createLink")}
              </Button>
            }
          >
            {t("scheduling.noLinkYetBody")}
          </EmptyState>
        </PanelBody>
      )}
      <MeetingLinkDrawer
        open={editing}
        onClose={() => setEditing(false)}
        profile={profile}
        onChangeHours={() => {
          toHours.current = true;
          setEditing(false);
        }}
        returnFocusTo={() =>
          toHours.current ? document.getElementById(AVAILABILITY_ID) : null
        }
      />
      <ReplaceAddressConfirm
        open={replacing}
        onClose={() => setReplacing(false)}
      />
    </Panel>
  );
}

// The video column, in words: the calendar's own app, the host's own place,
// none, or not set while no calendar names an app.
function videoText(t: Translator, profile: Profile): string {
  const video = videoOf(profile);
  if (video === "own") return t("scheduling.video.ownShort");
  if (video === "none") return t("scheduling.video.none");
  if (profile.provider === "") return t("scheduling.videoNotSet");
  return VIDEO_APP_NAME[PROVIDER_VIDEO_APP[profile.provider]];
}

// The lengths the main link offers its guest, its default first, as the
// server's bookingLengths lists them. The host profile's offered_lengths is
// the list of extras a save writes, so it cannot carry the default too.
function bookingLengths(profile: Profile): number[] {
  return [
    ...new Set([profile.duration_minutes, ...(profile.offered_lengths ?? [])]),
  ];
}

// Beside a main link that offers several lengths, the link's own address
// names its default length.
function LinkCell({
  profile,
  main,
}: Readonly<{ profile: Profile; main: boolean }>) {
  const t = useT();
  return (
    <CellStack>
      <span className="t-name meeting-link-title">
        {profile.title}
        {main && (
          <>
            {" "}
            <span className="t-caption">{t("scheduling.mainLink")}</span>
          </>
        )}
      </span>
      <span className="t-caption meeting-link-url">
        {profile.public_url ?? t("scheduling.publicUrlMissing")}
      </span>
    </CellStack>
  );
}

// The link that opens the main page at one of its extra lengths.
function lengthLink(publicUrl: string, minutes: number): string {
  const link = new URL(publicUrl);
  link.searchParams.set("l", identifierNumber(minutes));
  return link.href;
}

// Every length the main link offers. An extra length keeps a link of its own
// (?l=N) that opens the page at that length, so a host can still share it.
function LengthCell({ profile }: Readonly<{ profile: Profile }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const markShared = useMarkBookingShared();
  return (
    <CellStack>
      {bookingLengths(profile).map((minutes) => {
        const length = plural("scheduling.minutes", minutes, {
          count: formatNumber(minutes, locale),
        });
        return (
          <span key={minutes}>
            {length}
            {minutes !== profile.duration_minutes && profile.public_url && (
              <CopyAction
                text={lengthLink(profile.public_url, minutes)}
                labels={{
                  copy: t("scheduling.copyLengthLink", { length }),
                  copied: t("scheduling.copied"),
                  remedy: t("scheduling.copyFallback"),
                }}
                onCopied={markShared}
              />
            )}
          </span>
        );
      })}
    </CellStack>
  );
}

function RowStatus({
  status,
}: Readonly<{ status: Readonly<{ kind: StatusKind; key: MessageKey }> }>) {
  const t = useT();
  return <StatusBadge kind={status.kind} label={t(status.key)} />;
}

function LinkActions({
  profile,
  onEdit,
  onReplace,
}: Readonly<{ profile: Profile; onEdit: () => void; onReplace: () => void }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const length = plural("scheduling.minutes", profile.duration_minutes, {
    count: formatNumber(profile.duration_minutes, locale),
  });
  const copy = useCopyBookingLink(profile.public_url ?? "", {
    copy: t("scheduling.copyLink"),
    copied: t("scheduling.copied"),
    remedy: t("scheduling.copyFallback"),
  });
  return (
    <div className="cell-actions">
      <Button disabled={!profile.public_url} onClick={copy.copy}>
        <Copy aria-hidden />
        {copy.label}
      </Button>
      <OverflowMenu
        label={t("scheduling.linkActions", {
          name: `${profile.title}, ${length}`,
        })}
        glyphs="action"
      >
        <Button action="edit" onClick={onEdit}>
          {t("scheduling.editLink")}
        </Button>
        <Button
          action="preview"
          onClick={() => navigate({ screen: "book", id: "preview" })}
        >
          {t("scheduling.preview")}
        </Button>
        <Button action="issueLink" onClick={onReplace}>
          {t("scheduling.replaceAddress")}
        </Button>
      </OverflowMenu>
      {copy.notice}
    </div>
  );
}

/** Bookings are live and nothing lands in a calendar: say so, with both ways out. */
function NoInvitationsCallout({
  standing,
  connection,
  pausing,
  onPause,
}: Readonly<{
  standing: CalendarStanding;
  connection: CaptureConnection | undefined;
  pausing: boolean;
  onPause: () => void;
}>) {
  const t = useT();
  const calendar = useCalendarConnect();
  const known =
    (standing === "expired" || standing === "readOnly") &&
    (connection?.provider === "gcal" || connection?.provider === "graphcal")
      ? connection.provider
      : null;
  return (
    <Callout
      tone="warning"
      kind="standing"
      title={t("scheduling.liveNoInvitesTitle")}
      actions={
        <>
          {!calendar.refusal && (
            <Button
              variant="primary"
              pending={calendar.connect.isPending}
              onClick={() => calendar.start(known ?? calendar.target)}
            >
              {t("scheduling.reconnectCalendar")}
            </Button>
          )}
          <Button pending={pausing} onClick={onPause}>
            {t("scheduling.pause")}
          </Button>
        </>
      }
    >
      <p>{attentionBody(t, standing, connection)}</p>
      {calendar.refusal && <p>{t(calendar.refusal)}</p>}
      <ConnectRefusal connect={calendar.connect} />
    </Callout>
  );
}

function attentionBody(
  t: Translator,
  standing: CalendarStanding,
  connection: CaptureConnection | undefined,
): string {
  const provider = calendarName(t, connection?.provider ?? "");
  if (standing === "expired")
    return t("scheduling.attentionExpired", { provider });
  if (standing === "readOnly")
    return t("scheduling.attentionReadOnly", { provider });
  return t("scheduling.attentionMissing");
}

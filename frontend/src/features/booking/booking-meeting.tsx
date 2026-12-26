import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import {
  DeliveryCard,
  InvitationBadge,
  MeetingFacts,
  openCalendarLabel,
} from "../../components/booking-meeting-parts";
import { GoneNotice } from "../../components/gonenotice";
import { MeetingBriefDrawer } from "../../components/meetingbrief/drawer";
import { ActionRow } from "../../design-system/actionrow";
import { Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { ChevronLeft } from "../../design-system/icons";
import { OffsiteLink } from "../../design-system/offsitelink";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { useWaited } from "../../design-system/waited";
import { formatDayFull, formatTimeRange } from "../../format/meetingtime";
import { useLocale, useT } from "../../i18n";
import { stepBackOutOf } from "../../lib/historydepth";
import {
  INVITATION_IN_FLIGHT,
  meetingInvitationKey,
  useMeetingInvitation,
} from "../../lib/meeting-invitation-query";
import { problemCodeOf, throwProblem } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { useBookingTitle } from "./booking-common";
import { BookingReschedule } from "./booking-reschedule";
import "./booking-meeting.css";

type Invitation = components["schemas"]["MeetingInvitation"];
type Change = components["schemas"]["MeetingInvitationChange"];

// The host reaches a meeting from a contact, the worklist or a link in their
// calendar, so "back" is wherever they were; a page opened cold has no screen
// of ours behind it, whatever else the tab visited, and lands on home instead.
function leaveMeeting() {
  const here = globalThis.location.hash;
  stepBackOutOf(
    (hash) => hash === here,
    () => navigate({ screen: "home" }),
  );
}

export function BookingMeetingScreen({
  id,
  token,
}: Readonly<{ id?: string; token?: string }>) {
  const t = useT();
  const client = useQueryClient();
  const [cancelOpen, setCancelOpen] = useState(false);
  const [params] = useUrlParams();
  const [reschedule, setReschedule] = useState(
    params.get("reschedule") === "1",
  );
  const [brief, setBrief] = useState(false);
  const queryKey = meetingInvitationKey(id, token);
  const query = useMeetingInvitation(id, token);
  const change = useMutation({
    mutationFn: async (input: {
      id?: string;
      token?: string;
      body: Change;
    }) => {
      const result = input.token
        ? await api.PATCH("/public/meeting/{token}", {
            params: { path: { token: input.token } },
            body: input.body,
          })
        : await api.PATCH("/scheduling/invitations/{id}", {
            params: { path: { id: input.id ?? "" } },
            body: input.body,
          });
      if (result.error) throwProblem(result.error);
      return result.data;
    },
    onError: async () => {
      await client.invalidateQueries({ queryKey });
    },
    onSuccess: (value) => {
      client.setQueryData(queryKey, value);
      setCancelOpen(false);
      setReschedule(false);
    },
  });
  const host = !token;
  const changeError =
    problemCodeOf(change.error) === "conflict" ? (
      <ErrorLine>
        {t(host ? "scheduling.meetingChanged" : "book.meetingChanged")}
      </ErrorLine>
    ) : (
      <ErrorLine error={change.error} />
    );
  useBookingTitle(host ? null : t("book.meetingTitle"));
  return (
    <div className={host ? "book-page" : "book-guest-page"}>
      <div className="book-guest-column">
        {host && (
          <div>
            <Button variant="link" onClick={leaveMeeting}>
              <ChevronLeft aria-hidden="true" />
              {t("scheduling.backLink")}
            </Button>
          </div>
        )}
        <QueryGate
          pendingLabel={t("common.loading")}
          query={query}
          gone={host ? undefined : <GoneNotice messageKey="book.linkGone" />}
        >
          {(meeting) => {
            const cancelable =
              meeting.status !== "canceled" && meeting.status !== "canceling";
            const send = (body: Change) => change.mutate({ id, token, body });
            return (
              <div className={host ? "bookmeet bookmeet-host" : "bookmeet"}>
                <Panel>
                  <PanelBody className="bookmeet-main">
                    <MeetingHead meeting={meeting} host={host} />
                    <AttentionNotice
                      meeting={meeting}
                      host={host}
                      pending={change.isPending}
                      onRetry={() =>
                        send({ action: "retry", version: meeting.version })
                      }
                    />
                    <MeetingFacts meeting={meeting} host={host} />
                    <ActionRow>
                      {host && meeting.status === "confirmed" && (
                        <Button
                          variant="aiQuiet"
                          onClick={() => setBrief(true)}
                        >
                          {t("scheduling.prepare")}
                        </Button>
                      )}
                      {meeting.status === "confirmed" && (
                        <Button
                          aria-expanded={reschedule}
                          onClick={() => setReschedule(!reschedule)}
                        >
                          {t("scheduling.reschedule")}
                        </Button>
                      )}
                      {host && meeting.calendar_url && (
                        <OffsiteLink href={meeting.calendar_url}>
                          {openCalendarLabel(t, meeting.provider)}
                        </OffsiteLink>
                      )}
                      {cancelable && (
                        <Button
                          variant="danger"
                          disabled={change.isPending}
                          onClick={() => setCancelOpen(true)}
                        >
                          {t("scheduling.cancel")}
                        </Button>
                      )}
                    </ActionRow>
                    {meeting.status === "confirmed" && reschedule && (
                      <BookingReschedule
                        id={id}
                        token={token}
                        pending={change.isPending}
                        onSelect={(slot) =>
                          send({
                            action: "reschedule",
                            version: meeting.version,
                            ...slot,
                          })
                        }
                      />
                    )}
                    {!cancelOpen && changeError}
                  </PanelBody>
                </Panel>
                {host && <DeliveryCard status={meeting.status} />}
                {cancelable && (
                  <ConfirmModal
                    open={cancelOpen}
                    onClose={() => setCancelOpen(false)}
                    title={t("scheduling.cancel")}
                    confirmLabel={t("scheduling.cancel")}
                    confirmVariant="danger"
                    pending={change.isPending}
                    onConfirm={() =>
                      send({ action: "cancel", version: meeting.version })
                    }
                  >
                    <p>
                      {t(
                        host
                          ? "scheduling.cancelConfirm"
                          : "book.cancelConfirm",
                      )}
                    </p>
                    {changeError}
                  </ConfirmModal>
                )}
              </div>
            );
          }}
        </QueryGate>
        {host && id && brief && (
          <MeetingBriefDrawer
            activityId={id}
            open
            onClose={() => setBrief(false)}
          />
        )}
      </div>
    </div>
  );
}

/** Where the invitation stands, then what the meeting is and when. */
function MeetingHead({
  meeting,
  host,
}: Readonly<{ meeting: Invitation; host: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <div className="bookmeet-head">
      <div role="status">
        {INVITATION_IN_FLIGHT.has(meeting.status) ? (
          <DeliveryProgress
            key={meeting.status}
            status={meeting.status}
            host={host}
          />
        ) : (
          <InvitationBadge status={meeting.status} />
        )}
      </div>
      <Heading as="h1" size="large">
        {meeting.subject || t("contact.meetings.untitled")}
      </Heading>
      <p className="t-num">
        {formatDayFull(meeting.start, locale, zone)} ·{" "}
        {formatTimeRange(meeting.start, meeting.end, locale, zone)}
      </p>
    </div>
  );
}

// Past this a wait is no longer the calendar's usual few seconds, and the
// reader is told the work goes on without them. Keyed by status, so a new
// change starts its own clock.
const SLOW_DELIVERY_MS = 15_000;

const PROGRESS_COPY = {
  host: {
    pending: "scheduling.progress.pending",
    rescheduling: "scheduling.progress.rescheduling",
    canceling: "scheduling.progress.canceling",
    slow: "scheduling.progress.slow",
  },
  guest: {
    pending: "book.progress.pending",
    rescheduling: "book.progress.rescheduling",
    canceling: "book.progress.canceling",
    slow: "book.progress.slow",
  },
} as const;

// While the calendar works, the page says what is happening and shows it is
// moving. A small badge alone read as a page that had stopped.
function DeliveryProgress({
  status,
  host,
}: Readonly<{ status: Invitation["status"]; host: boolean }>) {
  const t = useT();
  const slow = useWaited(SLOW_DELIVERY_MS);
  const copy = PROGRESS_COPY[host ? "host" : "guest"];
  const line =
    status === "canceling"
      ? copy.canceling
      : status === "rescheduling"
        ? copy.rescheduling
        : copy.pending;
  return (
    <Callout tone="info" busy title={t(`scheduling.${status}`)}>
      <p>{t(line)}</p>
      {slow && <p>{t(copy.slow)}</p>}
    </Callout>
  );
}

// A calendar that refused the invitation is the one state that asks the host
// for a move, and retrying comes before giving up: it resends the SAME
// invitation, so it cannot double-book the guest.
function AttentionNotice({
  meeting,
  host,
  pending,
  onRetry,
}: Readonly<{
  meeting: Invitation;
  host: boolean;
  pending: boolean;
  onRetry: () => void;
}>) {
  const t = useT();
  if (meeting.status !== "needs_attention") return null;
  if (!host) return <Callout tone="warning" title={t("book.recovery")} />;
  // A refused calendar parked every queued invitation of the host. Retrying
  // one would fail the same way; reconnecting sends them all on.
  if (meeting.attention_reason === "calendar_disconnected")
    return (
      <Callout
        tone="warning"
        title={t("scheduling.calendarDisconnectedTitle")}
        actions={
          <Button
            variant="primary"
            onClick={() => navigate({ screen: "settings", id: "connections" })}
          >
            {t("scheduling.reconnectCalendar")}
          </Button>
        }
      >
        <p>{t("scheduling.calendarDisconnectedHelp")}</p>
      </Callout>
    );
  return (
    <Callout
      tone="warning"
      title={t("scheduling.attentionTitle")}
      actions={
        <Button variant="primary" pending={pending} onClick={onRetry}>
          {t("scheduling.retry")}
        </Button>
      }
    >
      <p>{t("scheduling.hostRecovery")}</p>
      <p>{t("scheduling.retryHelp")}</p>
    </Callout>
  );
}

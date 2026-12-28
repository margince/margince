// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Who took part in a meeting or call that is already logged. It holds the
// fields the outcome dialog shows. It also holds the small dialog that a call
// or an unanswered meeting opens.

import {
  type QueryKey,
  useMutation,
  useQueries,
  useQueryClient,
} from "@tanstack/react-query";
import { useId, useState } from "react";
import type { components } from "../api/schema";
import { Button, Modal } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { Heading } from "../design-system/heading";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import type { MeetingAttendees } from "../lib/activitybody";
import { useActivity } from "../lib/activityread";
import {
  type AttendeePatch,
  attendeeEditKeys,
  attendeePatch,
  attendeesEditable,
  loggerOf,
} from "../lib/attendeeedit";
import { entityReferenceObserverQuery } from "./entityref.queries";
import { MeetingAttendeeFields } from "./meetingattendees";
import { writeMeetingAttendees } from "./taskactions.rowwrites";

type Activity = components["schemas"]["Activity"];

/**
 * The attendees an entry was read with, and the ones now picked. `attendees` is null
 * until the read and the contact names have arrived. The form then never draws
 * an empty list that a save would send.
 */
export function useMeetingAttendeeDraft(activity: Activity | undefined) {
  const contactIds = (activity?.links ?? [])
    .filter((link) => link.entity_type === "contact")
    .map((link) => link.entity_id);
  const names = useQueries({
    queries: contactIds.map((id) =>
      entityReferenceObserverQuery("contact", id),
    ),
  });
  const [seed, setSeed] = useState<MeetingAttendees | null>(null);
  const [attendees, setAttendees] = useState<MeetingAttendees | null>(null);
  // Seeded during render, as the outcome dialog does, so no empty frame paints first.
  if (
    attendees === null &&
    activity &&
    names.every((read) => !read.isPending)
  ) {
    const read: MeetingAttendees = {
      contacts: contactIds.map((id, i) => ({
        id,
        name: names[i]?.data?.name ?? id,
      })),
      colleagueIds: activity.colleague_ids ?? [],
    };
    setSeed(read);
    setAttendees(read);
  }
  return { seed, attendees, setAttendees };
}

/**
 * The attendee part of the outcome dialog's edit. It gives the fields while the
 * entry allows them, and the lists that changed to send.
 */
export function useOutcomeAttendees(
  activity: Activity | undefined,
  on: boolean,
) {
  const editing = on && activity !== undefined && attendeesEditable(activity);
  const { seed, attendees, setAttendees } = useMeetingAttendeeDraft(
    editing ? activity : undefined,
  );
  return {
    fields: (disabled: boolean) =>
      editing && activity && attendees ? (
        <AttendeeEditFields
          activity={activity}
          value={attendees}
          onChange={setAttendees}
          disabled={disabled}
        />
      ) : null,
    patch: (): AttendeePatch | undefined =>
      seed && attendees ? attendeePatch(seed, attendees) : undefined,
    staleKeys: (): QueryKey[] =>
      seed && attendees ? attendeeEditKeys(seed, attendees) : [],
  };
}

export function AttendeeEditFields({
  activity,
  value,
  onChange,
  disabled,
}: Readonly<{
  activity: Activity;
  value: MeetingAttendees;
  onChange: (next: MeetingAttendees) => void;
  disabled?: boolean;
}>) {
  return (
    <MeetingAttendeeFields
      // The entry's own record is not open here, so nothing is left out of the search.
      entityType="deal"
      entityId={activity.id}
      value={value}
      onChange={onChange}
      disabled={disabled}
      lockedColleagueId={loggerOf(activity)}
    />
  );
}

/** "Edit attendees": the attendees alone, for a call or a meeting the outcome dialog does not edit. */
export function EditAttendeesDialog({
  id,
  invalidateKeys,
  onClose,
}: Readonly<{
  id: string;
  invalidateKeys: readonly QueryKey[];
  onClose: () => void;
}>) {
  const t = useT();
  const toast = useToast();
  const titleId = useId();
  const formId = useId();
  const queryClient = useQueryClient();
  const read = useActivity(id);
  const { seed, attendees, setAttendees } = useMeetingAttendeeDraft(read.data);
  const save = useMutation({
    // The version travels as a variable: a closure would read the last committed render.
    mutationFn: (input: {
      patch: ReturnType<typeof attendeePatch>;
      version: number | undefined;
      staleKeys: QueryKey[];
    }) =>
      writeMeetingAttendees(
        { id, version: input.version, attendees: input.patch },
        t,
      ),
    onSuccess: (_saved, input) => {
      for (const queryKey of [...invalidateKeys, ...input.staleKeys]) {
        queryClient.invalidateQueries({ queryKey });
      }
      queryClient.invalidateQueries({ queryKey: ["activity", id] });
      toast.show(t("meeting.attendeesSaved"));
      onClose();
    },
  });
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" id={titleId} className="t-h2 modal-title">
        {t("meeting.editAttendees")}
      </Heading>
      {read.isPending && (
        <p className="t-caption">{t("worklist.verb.meetingReading")}</p>
      )}
      <ErrorLine error={read.error} />
      {read.data && seed && attendees && (
        <>
          <form
            id={formId}
            className="form-stack"
            onSubmit={(event) => {
              event.preventDefault();
              const patch = attendeePatch(seed, attendees);
              if (save.isPending) return;
              if (Object.keys(patch).length === 0) {
                onClose();
                return;
              }
              save.mutate({
                patch,
                version: read.data?.version,
                staleKeys: attendeeEditKeys(seed, attendees),
              });
            }}
          >
            <AttendeeEditFields
              activity={read.data}
              value={attendees}
              onChange={setAttendees}
              disabled={save.isPending}
            />
            <ErrorLine error={save.error} />
          </form>
          <div className="actions">
            <Button variant="ghost" type="button" onClick={onClose}>
              {t("common.close")}
            </Button>
            <Button
              variant="primary"
              type="submit"
              form={formId}
              pending={save.isPending}
            >
              {t("record.save")}
            </Button>
          </div>
        </>
      )}
    </Modal>
  );
}

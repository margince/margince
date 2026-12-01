// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { contact360Query } from "../../lib/contact.queries";
import { problemStatus, unwrap } from "../../lib/problem";
import type { ComposeAccess } from "./composeaccess";

/** The record a meeting face to face is noted on: the one the mail is about. */
export type MeetingSubject = Readonly<{
  kind: "contact" | "lead";
  id: string;
}>;

/**
 * "We met in person": the rep's word that they met, noted on the contact before
 * the send. The meeting is the evidence the engine reads for a personal
 * follow-up, so it is written first. It is written once per composition, so a
 * second press after a refused send does not note it twice.
 */
export function useMeeting(
  open: boolean,
  subject: MeetingSubject | null,
  access: ComposeAccess,
) {
  const queries = useQueryClient();
  const [on, setOn] = useState(false);
  const [failed, setFailed] = useState(false);
  const [refusal, setRefusal] = useState<unknown>(null);
  const [recorded, setRecorded] = useState("");
  // A closed composer forgets the meeting, so the next message starts unpicked.
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (!open) {
      setOn(false);
      setFailed(false);
      setRefusal(null);
      setRecorded("");
    }
  }
  const canRecord = subject !== null && access.mayWrite;
  const record = async () => {
    if (!subject || !on) return;
    const key = `${subject.kind}:${subject.id}`;
    if (recorded === key) return;
    setFailed(false);
    setRefusal(null);
    const path = { params: { path: { id: subject.id } } };
    const body = {
      kind: "in_person" as const,
      // The sender's own statement is the whole evidence of a meeting.
      note: MEETING_NOTE,
      occurred_at: new Date().toISOString(),
      asks_for_quote: false,
    };
    try {
      unwrap(
        subject.kind === "lead"
          ? await api.POST("/leads/{id}/consent/qualifying-events", {
              ...path,
              body,
            })
          : await api.POST("/contacts/{id}/consent/qualifying-events", {
              ...path,
              body,
            }),
      );
    } catch (error) {
      // A 403 will not pass on a second press, so it says the server's own
      // reason instead of "try again". The row is read again in case it says
      // the member lost the right to change it.
      if (problemStatus(error) === 403) {
        setRefusal(error);
        access.refresh();
      } else {
        setFailed(true);
      }
      throw error;
    }
    setRecorded(key);
    if (subject.kind === "contact") {
      await queries.invalidateQueries({
        queryKey: contact360Query(subject.id).queryKey,
      });
    }
  };
  return {
    access,
    canRecord,
    // A failed re-read of the row is no answer, so a pick made while the row
    // allowed it stands. The row's explicit "no" or the server's 403 ends it.
    on: on && subject !== null && !access.readOnly,
    setOn,
    failed,
    refusal,
    record,
  };
}

/** The note a stated meeting carries. Stored data, so it is not translated. */
export const MEETING_NOTE = "Met in person, as stated by the sender.";

export type Meeting = ReturnType<typeof useMeeting>;

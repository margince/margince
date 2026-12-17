// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import type { ActionKey } from "../design-system/actionicons";
import { Button, Field, Modal, Textarea } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { Heading } from "../design-system/heading";
import { NoteMarkdown } from "../design-system/markdown";
import { useFieldFaults } from "../design-system/savepage";
import { useToast } from "../design-system/toast";
import { TranscriptReadCard } from "../design-system/transcriptread";
import { useLocale, useT } from "../i18n";
import { useActivity } from "../lib/activityread";
import { useCanWrite, useCanWriteRecord } from "../lib/capability";
import { meetingNotesText } from "../lib/meetingrecord";
import { blankRequired, unwrap } from "../lib/problem";
import { TranscriptUploadField, useReportUnattached } from "./logactivityfiles";

import {
  type MeetingTranscriptDraft,
  useMeetingTranscriptDraft,
} from "./meetingtranscripts.draft";

type Activity = components["schemas"]["Activity"];
type Props = Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
}>;

/** Opens the existing meeting's notes and transcripts from either record list. */
export function MeetingTranscripts({
  activity,
  invalidateKeys,
  action,
}: Props & Readonly<{ action?: ActionKey }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const draft = useMeetingTranscriptDraft();
  if (
    activity.kind !== "meeting" ||
    activity.source_system === "transcript" ||
    activity.content_state === "withheld"
  )
    return null;
  return (
    <>
      <Button action={action} onClick={() => setOpen(true)}>
        {t("meeting.transcripts")}
      </Button>
      {open && (
        <MeetingTranscriptDialog
          id={activity.id}
          draft={draft}
          invalidateKeys={invalidateKeys}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function MeetingTranscriptDialog({
  id,
  draft,
  invalidateKeys,
  onClose,
}: Readonly<{
  id: string;
  draft: MeetingTranscriptDraft;
  invalidateKeys: readonly QueryKey[];
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const meeting = useActivity(id);
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" id={titleId} className="t-h2 modal-title">
        {t("meeting.transcripts")}
      </Heading>
      <ErrorLine error={meeting.error} />
      {meeting.data && meeting.data.content_state !== "withheld" ? (
        <MeetingTranscriptContents
          activity={meeting.data}
          draft={draft}
          invalidateKeys={invalidateKeys}
          onClose={onClose}
        />
      ) : (
        <div className="actions">
          <Button onClick={onClose}>{t("common.close")}</Button>
        </div>
      )}
    </Modal>
  );
}

function MeetingTranscriptContents({
  activity,
  invalidateKeys,
  draft,
  onClose,
}: Props & Readonly<{ draft: MeetingTranscriptDraft; onClose: () => void }>) {
  const t = useT();
  const formId = useId();
  const client = useQueryClient();
  const toast = useToast();
  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults();
  const writable = useCanWriteRecord("activity", activity);
  const canCreate = useCanWrite("activity", "create");
  const {
    body,
    setBody,
    file,
    setFile,
    stored,
    readingFile,
    setReadingFile,
    key,
    saving,
  } = draft;
  const report = useReportUnattached();
  const queryKey = ["meeting-transcripts", activity.id];
  const transcripts = useInfiniteQuery({
    queryKey,
    initialPageParam: "",
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/activities", {
          params: {
            query: {
              source_activity_id: activity.id,
              kind: ["meeting"],
              limit: 50,
              cursor: pageParam || undefined,
            },
          },
        }),
        t,
      ),
    getNextPageParam: (last) =>
      last.page.has_more ? (last.page.next_cursor ?? undefined) : undefined,
    gcTime: 0,
  });
  const save = useMutation({
    mutationFn: draft.save,
    onSuccess: (failures) => {
      client.invalidateQueries({ queryKey });
      client.invalidateQueries({ queryKey: ["activity", activity.id] });
      client.invalidateQueries({ queryKey: ["attachments"] });
      for (const queryKey of invalidateKeys)
        client.invalidateQueries({ queryKey });
      if (failures.length) report(failures);
      else toast.show(t("tasks.logged"));
    },
  });
  const notes = meetingNotesText(activity);
  const canAdd =
    writable &&
    canCreate &&
    !activity.archived_at &&
    (activity.meeting_status === "held" || activity.awaiting_outcome);
  return (
    <>
      <div className="form-stack">
        <Heading size="small" as="h3">
          {activity.subject ?? t("meeting.transcripts")}
        </Heading>
        <p className="t-caption">{t("meeting.internalNotesHelp")}</p>
        {activity.meeting_status && (
          <p>
            {t("history.field.meeting_status")}:{" "}
            {t(`history.value.meeting_status.${activity.meeting_status}`)}
          </p>
        )}
        {notes && <NoteMarkdown source={notes} />}
        <ErrorLine error={transcripts.error} />
        {transcripts.data?.pages
          .flatMap((page) => page.data)
          .filter((row) => row.source_system === "transcript")
          .map((row) => (
            <section key={row.id}>
              <Heading size="small" as="h3">
                {row.subject ?? t("meeting.transcripts")}
              </Heading>
              <TranscriptReadCard activityId={row.id} />
            </section>
          ))}
        {transcripts.hasNextPage && (
          <Button
            pending={transcripts.isFetchingNextPage}
            onClick={() => void transcripts.fetchNextPage()}
          >
            {t("list.loadMore")}
          </Button>
        )}
        {!writable && <p className="t-caption">{t("meeting.readOnly")}</p>}
        {canAdd && (
          <form
            id={formId}
            ref={faultsRoot}
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              if (saving || readingFile) return;
              if (
                faults.show(
                  blankRequired(locale, {
                    body: [t("meeting.transcriptText"), body],
                  }),
                )
              )
                return;
              save.mutate({ meeting: activity, body, file, key });
            }}
          >
            <div className="form-stack">
              <Field
                label={t("meeting.transcriptText")}
                required
                error={faults.of("body")}
              >
                {(control) => (
                  <Textarea
                    {...control}
                    disabled={saving || stored || readingFile}
                    value={body}
                    onChange={(event) => {
                      faults.edited("body", save);
                      setBody(event.target.value);
                      setFile(undefined);
                    }}
                  />
                )}
              </Field>
              <TranscriptUploadField
                onText={(text) => {
                  faults.edited("body", save);
                  setBody(text);
                }}
                onFile={setFile}
                disabled={saving || stored || readingFile}
                onReadingChange={setReadingFile}
              />
            </div>
            {file && <p className="t-caption">{file.name}</p>}
            {stored && <p role="status">{t("meeting.transcriptFileRetry")}</p>}
            <ErrorLine error={save.error} />
          </form>
        )}
      </div>
      <div className="actions">
        <Button onClick={onClose}>{t("common.close")}</Button>
        {canAdd && (
          <Button
            variant="primary"
            type="submit"
            form={formId}
            pending={saving || readingFile}
          >
            {t("record.save")}
          </Button>
        )}
      </div>
    </>
  );
}

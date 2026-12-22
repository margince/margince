import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useRef, useState } from "react";
import { api } from "../api/client";
import { useIdempotencyKey } from "../api/idempotencykey";
import { Button, Checkbox, Field, TextInput } from "../design-system/atoms";
import { DateInput, isoOrBlank } from "../design-system/dateinput";
import { refuseUnreadableField } from "../design-system/formvalidity";
import { Panel, PanelBody } from "../design-system/panel";
import { useSinglePress } from "../design-system/presslatch";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  type ActivityDraft,
  activityRequestBody,
  canHaveTranscript,
  draftHoldsWork,
  draftSaysSomething,
  freshDraft,
  KINDS_WITH_A_CONTACT,
  type MeetingAttendees,
  NO_ATTENDEES,
  subjectIsRequired,
  todayDay,
} from "../lib/activitybody";
import type { EntityKind } from "../lib/entity";
import { unwrap } from "../lib/problem";
import { useViewerZone } from "../lib/viewerzone";
import { ActivityBodyField } from "./activitybodyfield";
import { useActivityGate } from "./activitygate";
import { TaskAssigneeField } from "./assigneepicker";
import { LogActivityEntries } from "./extensionentries";
import {
  dueDayChange,
  FollowUpTaskFields,
  TaskTimeField,
} from "./followuptaskfields";
import { CallOutcomeField } from "./logactivity.calloutcome";
import { MessageChannelField, useMessageChannel } from "./logactivity.channel";
import { useActivityCustomFields } from "./logactivity.custom";
import { dueBoundsOf, earliestDayOf, latestDayOf } from "./logactivity.days";
import { useLogDealFiling } from "./logactivity.dealfiling";
import { activityLogKeys, failedLogKeys } from "./logactivity.keys";
import { ActivityKindField } from "./logactivity.kindfield";
import {
  type MeetingRecord,
  recordOnMeeting,
  transcriptRecords,
  useRecordOfMeeting,
} from "./logactivity.openmeeting";
import { PolishWording } from "./logactivity.polish";
import { useCreateOncePerKey } from "./logactivity.retry";
import {
  completeLoggedTask,
  LogErrorLine,
  TaskCompletionChoice,
  TaskLeftOpenError,
} from "./logactivity.taskcompletion";
import {
  attachLoggedFiles,
  LogActivityFilesField,
  type PickedFile,
  TranscriptUploadField,
  useReportUnattached,
} from "./logactivityfiles";
import { MeetingAttendeeFields } from "./meetingattendees";
import { assignedRecord } from "./recordassignments.queries";
import { TaskTypeField } from "./tasktype";
import { useTaskUpdate } from "./taskwrite";
import { useUnsavedGuard } from "./unsaved";

export type OpeningKind = "note" | "task" | "call" | "meeting";

/** The first thing that still stops the save, as the sentence that says so. */
function missingFromLog(
  draft: ActivityDraft,
  unpicked: Readonly<{ attendee: boolean; channel: boolean }>,
): MessageKey | undefined {
  if (!draftSaysSomething(draft)) return "log.reason.subject";
  if (draft.kind !== "task" && draft.followUp?.subject.trim() === "") {
    return "log.reason.followUp";
  }
  if (unpicked.attendee) return "log.reason.attendee";
  return unpicked.channel ? "log.reason.channel" : undefined;
}

/** Log, or why it is off. The reason waits until the writer has started: an
 *  untouched form is plainly empty. */
function LogSubmit({
  formId,
  label,
  draft,
  missing,
  filing,
  pending,
  logged,
}: Readonly<{
  formId: string;
  label: string;
  draft: ActivityDraft;
  missing: MessageKey | undefined;
  filing: Readonly<{ blocked: boolean; reason?: string }>;
  pending: boolean;
  logged: boolean;
}>) {
  const t = useT();
  const open = !pending && !logged;
  const missingReason =
    open && missing && draftHoldsWork(draft) ? t(missing) : undefined;
  return (
    <Button
      variant="primary"
      type="submit"
      form={formId}
      disabled={open && (filing.blocked || missing !== undefined)}
      reason={filing.reason ?? missingReason}
      pending={pending}
      busyLabel={t("log.saving")}
    >
      {label}
    </Button>
  );
}

export function LogActivityForm({
  entityType,
  entityId,
  onLogged,
  askedKind,
  frame,
  onlyTasks = false,
  onlyNotes = false,
  sourceActivityId,
  taskToComplete,
  inheritSourceLinks = false,
  onLoggedOnly,
  initialDraft,
}: Readonly<{
  entityType?: EntityKind;
  entityId?: string;
  onLogged?: () => void;
  frame?: (body: ReactNode, submit: ReactNode) => ReactNode;
  // A new requested kind can arrive while the form stays mounted.
  askedKind?: OpeningKind;
  // Opened as Add task: no other kind is offered, so no date stops at today.
  onlyTasks?: boolean;
  onlyNotes?: boolean;
  initialDraft?: Readonly<
    Pick<ActivityDraft, "subject" | "body"> &
      Partial<Pick<ActivityDraft, "taskType" | "aiAssisted" | "assigneeId">>
  >;

  sourceActivityId?: string;
  taskToComplete?: Readonly<{ id: string; version?: number }>;
  inheritSourceLinks?: boolean;
  // Told when the activity is created but a step after it is left; a retry must
  // keep this form, and its idempotency key, mounted.
  onLoggedOnly?: () => void;
}>) {
  const t = useT();
  const toast = useToast();
  const formId = useId();
  const [markDone, setMarkDone] = useState(true);
  const [logged, setLogged] = useState(false);
  const uploadedFiles = useRef(new Set<File>());
  const queryClient = useQueryClient();
  const recordZone = useViewerZone();
  const reportUnattached = useReportUnattached();
  const [draft, setDraft] = useState<ActivityDraft>(() => ({
    ...freshDraft(recordZone, askedKind),
    ...initialDraft,
  }));
  // Follow a changed request before paint, preserving the words already entered.
  const [lastAsked, setLastAsked] = useState(askedKind);
  if (askedKind !== lastAsked) {
    setLastAsked(askedKind);
    if (askedKind !== undefined) {
      setDraft((current) => ({ ...current, kind: askedKind }));
    }
  }
  const [files, setFiles] = useState<readonly PickedFile[]>([]);
  const custom = useActivityCustomFields(draft.kind);
  const messageChannel = useMessageChannel(draft);
  const [attendees, setAttendees] = useState<MeetingAttendees>(NO_ATTENDEES);
  const asksAttendees = KINDS_WITH_A_CONTACT.has(draft.kind);
  const needsAttendee = entityType === "company" && asksAttendees;
  // The same test activityRequestBody sends source_system on.
  const transcript = canHaveTranscript(draft.kind) && draft.asTranscript;
  const recordOf = useRecordOfMeeting(
    entityType,
    entityId,
    draft,
    recordZone,
    attendees.contacts.map((contact) => contact.id),
  );
  const dealFiling = useLogDealFiling(
    entityType,
    entityId,
    asksAttendees && !recordOf.recordingFiledMeeting && !taskToComplete,
  );

  const { key: idempotencyKey, renew: renewKey } = useIdempotencyKey();
  const createOnce = useCreateOncePerKey();
  const taskUpdate = useTaskUpdate([]);
  const log = useMutation({
    mutationKey: ["activity-log", entityId],
    // Pass the zone with the mutation so a stale render cannot store the wrong day.
    mutationFn: async (input: {
      draft: ActivityDraft;
      zone: string;
      attendees: MeetingAttendees;
      idempotencyKey: string;
      files: readonly File[];
      record: MeetingRecord | undefined;
      completion: Readonly<{ id: string; version?: number }> | undefined;
      inheritSourceLinks: boolean;
    }) => {
      const recordsMeeting = transcriptRecords(input.record, input.draft);
      if (input.record && !recordsMeeting) {
        const id = await recordOnMeeting(
          { ...input, record: input.record, entityType, entityId },
          t,
        );
        return {
          id,
          unattached: await attachLoggedFiles(id, input.files),
          linkedDealIds: input.record.linkedDealIds ?? [],
        };
      }
      const created = await createOnce(
        input.idempotencyKey,
        {
          ...activityRequestBody(
            input.draft,
            entityType,
            entityId,
            input.zone,
            input.attendees,
          ),
          ...(input.inheritSourceLinks ? { links: undefined } : {}),
          ...(recordsMeeting ? { records_meeting_id: recordsMeeting } : {}),
        },
        async (body) =>
          unwrap(
            await api.POST("/activities", {
              params: { header: { "Idempotency-Key": input.idempotencyKey } },
              body,
            }),
            t,
          ),
      );
      // After the create: a file needs the activity's id as its parent.
      const unattached = await attachLoggedFiles(
        created.id,
        input.files,
        uploadedFiles.current,
      );
      if (input.completion && unattached.length === 0) {
        await completeLoggedTask(taskUpdate, input.completion.id, t);
      }
      return {
        id: created.id,
        unattached,
        linkedDealIds: created.linkedDealIds,
      };
    },
    onError: (error, input) => {
      if (error instanceof TaskLeftOpenError) {
        setLogged(true);
        onLoggedOnly?.();
      }
      recordOf.keep(input.record);
      for (const queryKey of failedLogKeys(input, entityType, entityId))
        queryClient.invalidateQueries({ queryKey });
    },
    onSuccess: (logged, input) => {
      reportUnattached(logged.unattached);
      if (input.completion)
        queryClient.invalidateQueries({
          queryKey: ["activity", input.completion.id],
        });
      recordOf.clear();
      dealFiling.clear();
      for (const queryKey of activityLogKeys(
        logged.id,
        input,
        entityType,
        entityId,
        logged.linkedDealIds,
      ))
        queryClient.invalidateQueries({ queryKey });
      if (input.completion && logged.unattached.length > 0) {
        toast.show(t("tasks.log.leftOpen"), { tone: "danger", sticky: true });
        setLogged(true);
        onLoggedOnly?.();
        return;
      }
      original.current = undefined;
      setDraft(freshDraft(input.zone, onlyTasks ? "task" : undefined));
      setAttendees(NO_ATTENDEES);
      setFiles([]);
      uploadedFiles.current.clear();
      custom.reset();
      renewKey();
      setLogged(false);
      onLogged?.();
    },
  });

  const original = useRef(initialDraft ? draft : undefined);
  const dirty = original.current
    ? original.current !== draft
    : draftHoldsWork(draft);
  useUnsavedGuard(files.length > 0 || dirty || custom.dirty);

  // Enter in a field submits past the Save button, so the form is latched too.
  const singlePress = useSinglePress(log.isPending);
  const setField = (patch: Partial<ActivityDraft>) =>
    setDraft((current) => ({ ...current, ...patch }));

  const submit = (
    <LogSubmit
      formId={formId}
      label={t(onlyTasks ? "log.addTask" : "log.save")}
      draft={draft}
      missing={missingFromLog(draft, {
        attendee: needsAttendee && attendees.contacts.length === 0,
        channel: messageChannel.missing,
      })}
      filing={dealFiling}
      pending={log.isPending}
      logged={logged}
    />
  );
  const completionControl = (
    <TaskCompletionChoice
      enabled={taskToComplete !== undefined}
      checked={markDone}
      onChange={setMarkDone}
      pending={log.isPending}
    />
  );
  // Once the activity exists, only its files and the task are left to finish.
  const draftFields = () => (
    <>
      <div className="form-row">
        {!onlyTasks && !onlyNotes && (
          <ActivityKindField
            value={draft.kind}
            offersTask={!taskToComplete}
            offersMessage={messageChannel.options.length > 0}
            onChange={(kind) => setField({ kind })}
          />
        )}
        <TaskTypeField
          active={draft.kind === "task"}
          value={draft.taskType}
          onChange={(taskType) => setField({ taskType })}
        />
        {/* One date box, prefilled with today: a task's due date, otherwise the
          day it happened (occurredFields), whose hint explains the cap. */}
        <Field
          label={draft.kind === "task" ? t("log.dueAt") : t("log.date")}
          hint={draft.kind === "task" ? undefined : t("log.dateHint")}
        >
          {(control) => (
            <DateInput
              {...control}
              value={isoOrBlank(draft.day)}
              // Match occurredFields so the picker and submission accept the same days.
              min={earliestDayOf(draft.kind, recordZone)}
              max={latestDayOf(draft.kind, recordZone)}
              {...dueBoundsOf(draft.kind, recordZone)}
              today={isoOrBlank(todayDay(draft.kind, recordZone)) || undefined}
              onChange={(event) => setField(dueDayChange(event.target.value))}
            />
          )}
        </Field>
        {draft.kind === "task" && (
          <TaskTimeField
            day={draft.day}
            value={draft.time}
            onChange={(time) => setField({ time })}
          />
        )}
      </div>
      {recordOf.question}
      <TaskAssigneeField
        active={draft.kind === "task"}
        value={draft.assigneeId}
        onChange={(value) => setField({ assigneeId: value })}
        records={assignedRecord(entityType, entityId)}
      />
      {asksAttendees && entityType && entityId && (
        <MeetingAttendeeFields
          entityType={entityType}
          entityId={entityId}
          value={attendees}
          onChange={setAttendees}
          disabled={log.isPending}
        />
      )}
      {dealFiling.field}
      <MessageChannelField
        active={draft.kind === "message"}
        options={messageChannel.options}
        value={messageChannel.channel}
        onChange={(channelProvider) => setField({ channelProvider })}
      />
      {draft.kind === "call" && (
        <CallOutcomeField
          value={draft.callOutcome}
          onChange={(callOutcome) => setField({ callOutcome })}
        />
      )}
      <Field label={t("log.subject")} required={subjectIsRequired(draft.kind)}>
        {(control) => (
          <TextInput
            {...control}
            value={draft.subject}
            onChange={(event) => setField({ subject: event.target.value })}
          />
        )}
      </Field>
      {canHaveTranscript(draft.kind) && (
        <Checkbox
          label={t("log.asTranscript")}
          checked={draft.asTranscript}
          onChange={(event) => setField({ asTranscript: event.target.checked })}
        />
      )}
      <ActivityBodyField
        label={transcript ? t("log.transcriptLabel") : t("log.body")}
        hint={transcript ? t("log.transcriptHint") : undefined}
        transcript={transcript}
        value={draft.body}
        onChange={(body) => setField({ body })}
      />
      <PolishWording
        words={draft}
        onChange={setField}
        offered={!transcript}
        entityType={entityType}
        entityId={entityId}
      />
      {custom.controls}
      {draft.kind !== "task" && (
        <FollowUpTaskFields
          value={draft.followUp}
          onChange={(followUp) => setField({ followUp })}
          records={assignedRecord(entityType, entityId)}
        />
      )}
      {transcript && (
        <TranscriptUploadField onText={(body) => setField({ body })} />
      )}
      <LogActivityEntries
        onlyTasks={onlyTasks}
        entityType={entityType}
        entityId={entityId}
      />
    </>
  );
  const form = (actions: ReactNode) => (
    <form
      id={formId}
      className="form-stack"
      onSubmit={singlePress((event) => {
        event.preventDefault();
        // Once the activity exists, a retry finishes what was sent, not the
        // draft as edited since.
        if (logged && log.variables) {
          log.mutate(log.variables);
          return;
        }
        if (dealFiling.blocked || refuseUnreadableField(event.currentTarget)) {
          return;
        }
        log.mutate({
          draft: {
            ...draft,
            dealFiling: dealFiling.request,
            channelProvider: messageChannel.channel,
            sourceActivityId,
            custom: custom.body(),
          },
          zone: recordZone,
          attendees,
          idempotencyKey,
          files: files.map((held) => held.file),
          record: taskToComplete ? undefined : recordOf.start(),
          completion: markDone ? taskToComplete : undefined,
          inheritSourceLinks,
        });
      })}
    >
      {logged ? <p>{t("tasks.log.loggedOnly")}</p> : draftFields()}
      <LogActivityFilesField
        key={idempotencyKey}
        files={files}
        onChange={setFiles}
        disabled={log.isPending}
      />
      {completionControl}
      <LogErrorLine error={log.error} />
      {actions}
    </form>
  );
  return frame
    ? frame(form(null), submit)
    : form(<div className="form-actions">{submit}</div>);
}

export function LogActivity({
  entityType,
  entityId,
  onLogged,
  askedKind,
}: Readonly<{
  entityType: EntityKind;
  entityId: string;
  onLogged?: () => void;
  askedKind?: OpeningKind;
}>) {
  const t = useT();
  const gate = useActivityGate(entityType);
  return (
    <Panel title={t("log.title")}>
      <PanelBody>
        {gate.refusalKey ? (
          <p>{t(gate.refusalKey)}</p>
        ) : (
          <LogActivityForm
            entityType={entityType}
            entityId={entityId}
            askedKind={askedKind}
            onLogged={onLogged}
          />
        )}
      </PanelBody>
    </Panel>
  );
}

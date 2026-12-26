import {
  type ComponentProps,
  type ComponentType,
  type ReactNode,
  type Ref,
  type RefCallback,
  useId,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import type { components } from "../api/schema";
import {
  Button,
  Checkbox,
  Modal,
  OverflowMenu,
  PendingBody,
} from "../design-system/atoms";
import { focusableWithin } from "../design-system/dialogfocus";
import { DrawerBody, DrawerHead } from "../design-system/drawerbands";
import { Heading } from "../design-system/heading";
import { ChevronDown } from "../design-system/icons";
import { MenuGroup } from "../design-system/overflowmenu";
import { WriteRefused } from "../design-system/querystates";
import { SourceEvidence } from "../design-system/sourceevidence";
import { useT } from "../i18n";
import { useCanWriteRecord } from "../lib/capability";
import { isWebsiteInquiryTask } from "../lib/websiteinquiries";
import {
  TaskHomeActions,
  TaskHomeFacts,
  TaskHomeHead,
  type TaskHomeLook,
} from "./taskdetail.home";
import { TaskHomeFold } from "./taskdetail.homefold";
import { TaskDetailReading, TaskDetailTitle } from "./taskdetailtext";
import "./taskactions.css";
import { ErrorLine } from "../design-system/errorline";
import { useActivity } from "../lib/activityread";
import { CallStartProvider } from "../lib/callstart";
import type { SourceOpenerFor } from "../lib/opensource";
import { useViewerId } from "../lib/session";
import { useTaskContact } from "../lib/taskcontact";
import { CallLogInline, useCallLogFor } from "./calllog.host";
import { HOLDER_REVIEW } from "./heldconversation";
import { useCompleteTask } from "./taskcomplete";
import { MeetingBriefLink, TaskDetailFootnote } from "./taskdetailfoot";
import { TaskDetailMeta } from "./taskdetailmeta";
import { type TaskContactMode, useTaskDetailSteps } from "./taskdetailsteps";
import { TaskNextStepsPending } from "./tasknextsteps";
import { taskOriginKey } from "./taskorigin";
import { TaskOutcomeForm } from "./taskoutcome";
import { TaskQuickActions } from "./taskquickactions";
import type { useTaskUpdate } from "./taskwrite";
import { TaskWriteFailure } from "./taskwritefailure";

// Acting on a task from the record it belongs to. The tasks screen owns the
// standing work queue; this is the same two verbs (complete, snooze) offered
// where the rep already is, plus the detail a next-step row has no room for.
//
// Which cached reads a task write invalidates depends on where it was written
// from, so the caller passes them in — the work queue is workspace-wide, the
// record's timeline is not.

export {
  readMeetingStatus,
  useAutomationRetry,
  useBounceSendAgain,
  useClaimSettle,
  useMeetingOutcome,
  useNoticeRead,
} from "./taskactions.rowwrites";
export { TaskDueDatePick } from "./taskduedatepick";
export { snoozedDueAt, TaskQuickActions } from "./taskquickactions";
export { useTaskDone, useTaskUpdate } from "./taskwrite";

type Activity = components["schemas"]["Activity"];

/**
 * TaskCompleteCheck is the tick itself: a checkbox for a row that names its
 * own verb, since ticking is completing. Its name is for screen readers only,
 * and names the task, so a box read out of its row still says what it does.
 * Every caller lists open tasks only, so the box starts unchecked. The row
 * leaves on the invalidated re-read, with the confirmation and its Undo raised
 * meanwhile.
 */
export function TaskCompleteCheck({
  activityId,
  subject,
  version,
  update,
}: Readonly<{
  activityId: string;
  subject: string;
  version: number | undefined;
  update: ReturnType<typeof useTaskUpdate>;
}>) {
  const t = useT();
  const complete = useCompleteTask(update);
  const isThisTask = update.variables?.id === activityId;
  const pending = update.isPending;
  // A rejected PATCH re-enables the box, unchecked, like a click that did
  // nothing; this line is what tells the two apart.
  const failed = update.isError && isThisTask;
  const name = t("tasks.completeNamed", { subject });
  return (
    <>
      <Checkbox
        label={<span className="sr-only">{name}</span>}
        checked={false}
        disabled={pending}
        onChange={() => complete(activityId, version)}
      />
      {failed && <ErrorLine error={update.error} inline />}
    </>
  );
}

/**
 * TaskDetailDialog opens one task where it was listed.
 *
 * A task has no screen of its own; it lives in a timeline. So the detail comes
 * to the reader, who stays on the account they are reading. The head says what
 * the task is and holds its verbs. The body opens on why it is on the list,
 * then what it came from.
 */
export function TaskDetailDialog({
  onClose,
  ...props
}: Readonly<
  { onClose: () => void } & Omit<
    ComponentProps<typeof TaskDetailPanel>,
    "Head" | "Body" | "ref"
  >
>) {
  const titleId = useId();
  const panel = useRef<TaskPanelHandle>(null);
  return (
    <Modal
      open
      onClose={onClose}
      labelledBy={titleId}
      intent="drawer"
      initialFocusTo={() => panel.current?.firstFocus() ?? null}
    >
      <TaskDetailPanel
        {...props}
        ref={panel}
        titleId={titleId}
        Head={DrawerHead}
        Body={DrawerBody}
      />
    </Modal>
  );
}

export type TaskPanelHandle = Readonly<{
  firstFocus: () => HTMLElement | null;
}>;

type HeadProps = Readonly<{ className?: string; children: ReactNode }>;
type BodyProps = HeadProps & Readonly<{ ref?: Ref<HTMLDivElement> }>;

const heldByAnother = (task: Activity | undefined, viewer?: string) =>
  Boolean(task?.assignee_id) && task?.assignee_id !== viewer;

/**
 * The task's head and body without a window around them.
 * The dialog above puts them in a drawer, and Home's drawer puts them in its panel.
 * The caller names the two bands, so each host keeps its own spacing.
 */
export function TaskDetailPanel({
  personal = false,
  contactMode,
  activityId,
  readOnly,
  update,
  openerFor,
  why,
  title,
  titleId,
  Head,
  Body,
  ref,
  home,
}: Readonly<{
  personal?: boolean;
  contactMode?: TaskContactMode;
  activityId: string;
  // An archived company takes no new activity, so the verbs below would only
  // be refused server-side — omitted here rather than disabled and left
  // visible.
  readOnly: boolean;
  update: ReturnType<typeof useTaskUpdate>;
  /** Opens the task's source whole; see `SourceEvidence`. */
  openerFor: SourceOpenerFor;
  // Why the task is on the list it was opened from, which only that list knows.
  why?: ReactNode;
  // The name the opening card gave the task, so the two read alike.
  title?: string;
  titleId?: string;
  Head: ComponentType<HeadProps>;
  Body: ComponentType<BodyProps>;
  ref?: Ref<TaskPanelHandle>;
  // Home's drawer: its record, why now, the verbs, the facts, then one fold.
  home?: TaskHomeLook;
}>) {
  const t = useT();
  const query = useActivity(activityId);
  const task: Activity | undefined = query.data;
  // The fetched activity carries the server's per-row answer, so the dialog
  // decides for every host whether its changes would be admitted.
  const rowWritable = useCanWriteRecord("activity", task);
  // Logged here rather than in the shell's drawer, which would cover the task.
  const callLog = useCallLogFor(useTaskContact(task).contact?.id);
  const [logging, setLogging] = useState(false);
  const body = useRef<HTMLDivElement>(null);
  const own = useRef<HTMLSpanElement>(null);
  const viewer = useViewerId(personal);
  const elsewhere = personal && heldByAnother(task, viewer);
  const canAct = Boolean(
    task && !task.is_done && !readOnly && rowWritable && !elsewhere,
  );
  const verbs = {
    contactMode,
    canAct,
    elsewhere,
    update,
    own,
    onLog: () => setLogging(true),
  };
  // Done, else the box: Enter on a first-focused step could send mail or
  // start a call, and on More it would open a menu.
  const firstFocus = () =>
    (own.current && focusableWithin(own.current)[0]) ??
    body.current?.closest<HTMLElement>('[role="dialog"]') ??
    null;
  useImperativeHandle(ref, () => ({ firstFocus }));
  // Opening the log form unmounts the verbs that held focus, and closing it
  // unmounts the form. Each move puts focus where the reader now is; the
  // microtask waits for the verbs the close brings back.
  const closeLog = () => setLogging(false);
  const formMounted: RefCallback<HTMLDivElement> = (el) => {
    if (el) {
      const controls = focusableWithin(el);
      (controls.find((c) => c.tagName !== "BUTTON") ?? controls[0])?.focus();
    } else queueMicrotask(() => firstFocus()?.focus());
  };
  // The verbs give way to the log form while it is open.
  const acting = logging ? undefined : task;
  const failure = acting && (
    <TaskWriteFailure taskId={acting.id} update={update} />
  );
  // What the reader holds open: the log form, or the call they started.
  const held = task && (
    <>
      {logging && (
        <div ref={formMounted}>
          <TaskOutcomeForm task={task} onLogged={closeLog} onBack={closeLog} />
        </div>
      )}
      {callLog.call && (
        <CallLogInline
          key={callLog.call.entityId}
          call={callLog.call}
          onClose={callLog.close}
        />
      )}
    </>
  );
  return (
    <CallStartProvider start={callLog.start}>
      {home ? (
        <Head className="work-detail">
          <TaskHomeHead task={task} look={home} titleId={titleId} />
          {acting && <TaskHomeActions {...verbs} task={acting} look={home} />}
          {failure}
        </Head>
      ) : (
        <Head className="task-detail-head">
          <Heading size="medium" as="h2" id={titleId}>
            {title ?? <TaskDetailTitle task={task} />}
          </Heading>
          {task && (
            <TaskDetailMeta task={task} update={update} canAct={canAct} />
          )}
          {acting && <TaskDetailVerbs {...verbs} task={acting} />}
          {failure}
        </Head>
      )}
      <Body ref={body}>
        {query.isPending && <PendingBody label={t("tasks.detailLoading")} />}
        <WriteRefused
          titleKey="tasks.detailLoadFailed"
          error={query.error}
          actions={
            <Button
              variant="ghost"
              pending={query.isFetching}
              onClick={() => query.refetch()}
            >
              {t("common.retry")}
            </Button>
          }
        />
        {task &&
          (home ? (
            <div className="work-detail">
              {held}
              <TaskHomeFacts task={task} look={home} />
              <TaskHomeFold task={task} look={home} openerFor={openerFor} />
            </div>
          ) : (
            <div className="form-stack task-detail-sections">
              {held}
              {why}
              <TaskDetailContext task={task} openerFor={openerFor} />
              <TaskDetailFootnote task={task} />
            </div>
          ))}
      </Body>
    </CallStartProvider>
  );
}

/**
 * At most three verbs: the type's own step, Done, and More. More holds the rest
 * in one order: log what happened, the other way to reach them, open them.
 */
function TaskDetailVerbs({
  contactMode,
  task,
  canAct,
  elsewhere,
  update,
  own,
  onLog,
}: Readonly<{
  task: Activity;
  canAct: boolean;
  /** A colleague holds it, so the reader's own panel offers no verbs. */
  elsewhere: boolean;
  update: ReturnType<typeof useTaskUpdate>;
  contactMode?: TaskContactMode;
  own: React.RefObject<HTMLSpanElement | null>;
  onLog: () => void;
}>) {
  const t = useT();
  // The type's own step is the panel's one filled verb, so Done steps back.
  const next = useTaskDetailSteps(task, contactMode);
  if (elsewhere || (!canAct && next.steps === null && !next.others))
    return null;
  return (
    <div className="task-detail-verbs">
      {/* Done's weight waits on the contact read, so its place is held. */}
      {canAct && next.pending && <TaskNextStepsPending />}
      {next.steps}
      {canAct && (
        <span ref={own} className="task-detail-own">
          <TaskQuickActions
            showComplete={!next.pending && task.source_system !== HOLDER_REVIEW}
            completeLabel={
              isWebsiteInquiryTask(task) ? t("inquiry.markHandled") : undefined
            }
            activityId={task.id}
            version={task.version}
            update={update}
            quiet={next.fills}
          />
        </span>
      )}
      <OverflowMenu
        label={t("tasks.more")}
        text={t("tasks.more")}
        face="button"
        icon={<ChevronDown aria-hidden="true" />}
        glyphs="action"
      >
        {/* The task's own record first, then the other ways to reach its
            contact. */}
        <MenuGroup>
          {canAct && (
            <Button action="logActivity" onClick={onLog}>
              {t("tasks.log.action")}
            </Button>
          )}
        </MenuGroup>
        <MenuGroup>{next.others}</MenuGroup>
      </OverflowMenu>
    </div>
  );
}

/** What the task came from: how it was made, its note, and its source. */
function TaskDetailContext({
  task,
  openerFor,
}: Readonly<{ task: Activity; openerFor: SourceOpenerFor }>) {
  const t = useT();
  const headingId = useId();
  const origin = taskOriginKey(task);
  if (!origin && !task.body && !task.source_activity_id) return null;
  return (
    <section className="task-detail-context" aria-labelledby={headingId}>
      <Heading size="medium" as="h3" id={headingId}>
        {t("tasks.context")}
      </Heading>
      {origin && <p className="t-body">{t(origin)}</p>}
      {task.body && <TaskDetailReading task={task} />}
      {task.source_activity_id && (
        <SourceEvidence
          activityId={task.source_activity_id}
          openerFor={openerFor}
        />
      )}
      <MeetingBriefLink task={task} />
    </section>
  );
}

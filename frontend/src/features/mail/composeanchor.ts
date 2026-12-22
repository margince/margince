import { useThreadProject } from "../../lib/activityfiling";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Dispatch,
  type SetStateAction,
  useEffect,
  useRef,
  useState,
} from "react";
import type { components } from "../../api/schema";
import { useRoster } from "../../components/entityref";
import { useSettledValue } from "../../design-system/debouncedsearch";
import { formatActivityWhen } from "../../format/activitywhen";
import { type Locale, useLocale, useT } from "../../i18n";
import { correspondenceSide } from "../../lib/messagevoice";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { recordNamesIn, useCompany360 } from "../companies/company360";
import { keptTag } from "./composedraftcall";
import type { RelinkKind } from "./composerelink";
import { useRecentConversations, useThreadMessages } from "./composethread";
import { replySubject } from "./replysubject";
import { rowAnswer } from "./rowanswer";
import { stripEveryKeyTag, withSubjectTag } from "./subjecttag";

type Activity = components["schemas"]["Activity"];
type ThreadProject = ReturnType<typeof useThreadProject>;

// What a conversation's rows are called. Colleagues come from the roster, the
// account's contacts from the record behind the drawer, whose read is cached.
export function useConversationNames(
  open: boolean,
  entityType: RelinkKind,
  entityId: string,
) {
  const viewerId = useViewerId(open);
  // roster-failure: names only; a miss reads as an unnamed colleague.
  const roster = useRoster("user", open);
  const namesCompany = useCompany360(entityType === "company" ? entityId : "");
  const colleagues = new Map(
    (roster.data ?? []).flatMap((entry) =>
      "display_name" in entry ? [[entry.id, entry.display_name] as const] : [],
    ),
  );
  const records = recordNamesIn(namesCompany.data);
  const nameOf = (linkType: string, linkId: string) =>
    linkType === "user" ? colleagues.get(linkId) : records(linkType, linkId);
  return { viewerId, nameOf };
}

// The colleagues whose mailboxes took a thread the reader's own did not. It
// stays empty until both reads settle, because an unresolved viewer would
// make every thread read as somebody else's.
export function colleagueMailboxesOf(
  mailboxes: readonly string[] | undefined,
  viewerId: string | undefined,
): string[] {
  if (mailboxes === undefined || viewerId === undefined) {
    return [];
  }
  // The reader's own copy is not somebody else's conversation.
  if (mailboxes.includes(viewerId)) {
    return [];
  }
  return mailboxes.filter((seat) => seat !== viewerId);
}

function answeringLineOf(
  answering: string | undefined,
  anchorRead: ThreadProject,
  replying: boolean,
  t: ReturnType<typeof useT>,
  locale: Locale,
  zone: string,
): { line: string; when?: string } {
  if (!answering) {
    return { line: t("compose.newEmail") };
  }
  const anchor = anchorRead.activity;
  if (!anchor?.occurred_at || anchor.content_state === "withheld") {
    return {
      line: t(
        anchorRead.failed ? "compose.threadFailed" : "compose.threadPending",
      ),
    };
  }
  const named = {
    subject: anchor.subject || t("email.noSubject"),
    when: formatActivityWhen(
      anchor.occurred_at,
      anchor.occurred_precision,
      locale,
      zone,
    ),
  };
  // Apart, so a narrow bar cuts the subject and still shows when it happened.
  if (!replying) {
    return {
      line: t("compose.aboutRow", named),
      when: t("compose.aboutWhen", named),
    };
  }
  const key =
    correspondenceSide(anchor) === "ours"
      ? "compose.followingUp"
      : "compose.replyingTo";
  return { line: t(key, named) };
}

// The window's name: the subject as typed, or what the message answers, or
// whom a new one is to. A bare project tag is not a subject anybody typed.
export function windowTitle(
  input: Readonly<{
    isChannelReply: boolean;
    wordingTitle: string;
    replying: boolean;
    /** The answered message; absent while it loads or after its read failed. */
    anchor: Readonly<{ subject?: string | null }> | undefined;
    subject: string;
    recordName: string | undefined;
    t: ReturnType<typeof useT>;
  }>,
): string {
  const { t } = input;
  // A channel reply keeps the send's own title.
  if (input.isChannelReply) return input.wordingTitle;
  if (stripEveryKeyTag(input.subject).trim()) return input.subject.trim();
  if (input.replying) {
    // An unread anchor is not one without a subject.
    if (!input.anchor) return t("compose.replyTitle");
    return replySubject(input.anchor.subject?.trim() || t("email.noSubject"));
  }
  return input.recordName
    ? t("compose.newEmailTo", { name: input.recordName })
    : t("compose.newEmail");
}

// Whether the thread pane rides beside the form. It holds its place while the
// anchor loads; a note is not a conversation, and a channel reply has no pane.
function conversationShown(
  read: Readonly<{
    isChannelReply: boolean;
    answering: string | undefined;
    anchorRead: ThreadProject;
    anchorUnresolved: boolean;
    conversation: ReturnType<typeof useThreadMessages>;
  }>,
): boolean {
  if (read.isChannelReply) {
    return false;
  }
  const kind = read.anchorRead.activity?.kind;
  const correspondence = kind !== undefined && rowAnswer(kind) === "reply";
  const { conversation } = read;
  const threadVisible =
    conversation.messages.length > 0 ||
    conversation.pending ||
    conversation.failed;
  if (correspondence && threadVisible) {
    return true;
  }
  return (
    read.anchorUnresolved || (Boolean(read.answering) && read.anchorRead.failed)
  );
}

// A reply's subject is offered once per anchor, and never over words the
// reader typed.
function useReplySubject(
  answering: string | undefined,
  anchorActivity: Activity | undefined,
  setSubject: Dispatch<SetStateAction<string>>,
) {
  const prefilledSubjects = useRef(new Set<string>());
  useEffect(() => {
    if (
      prefilledSubjects.current.has(answering ?? "") ||
      anchorActivity?.kind !== "email" ||
      !anchorActivity.subject?.trim() ||
      anchorActivity.content_state === "withheld"
    )
      return;
    prefilledSubjects.current.add(answering ?? "");
    const topic = replySubject(anchorActivity.subject);
    setSubject((current) =>
      stripEveryKeyTag(current).trim()
        ? current
        : withSubjectTag(topic, keptTag(current)),
    );
  }, [anchorActivity, answering, setSubject]);
}

// The conversation the composer answers: its anchor, its messages, the
// recent conversations offered when none is chosen, and the column layout.
export function useComposeThread({
  open,
  answering,
  rowKind,
  isChannelReply,
  entityType,
  entityId,
  nameOf,
  setSubject,
}: Readonly<{
  open: boolean;
  answering: string | undefined;
  /** The kind of the row that opened the composer, until its anchor is read. */
  rowKind?: Activity["kind"];
  isChannelReply: boolean;
  entityType: RelinkKind;
  entityId: string;
  nameOf: (linkType: string, linkId: string) => string | undefined;
  setSubject: Dispatch<SetStateAction<string>>;
}>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const anchorRead = useThreadProject(answering, open);
  const anchorActivity = anchorRead.activity;
  const replying =
    Boolean(answering) &&
    rowAnswer(anchorActivity?.kind ?? rowKind) === "reply";
  const conversation = useThreadMessages(open ? anchorActivity : undefined);
  // Named but not yet read: the column holds its place. A failed read is not
  // still arriving, so the pane lets go of it.
  const anchorUnresolved =
    Boolean(answering) && anchorActivity === undefined && !anchorRead.failed;
  // Mail is the transport that can open a conversation, so it alone offers.
  const offeringThreads = !isChannelReply;
  // Asked on a reply too: the rail keeps the other conversations beside the
  // one being answered, so the draft can move to one of them.
  const recent = useRecentConversations(
    entityType,
    entityId,
    open && offeringThreads,
    { nameOf, t, locale },
  );
  // A search reads its own list. The bar's count, and whether threads are
  // offered at all, stay those of the record.
  const [search, setSearch] = useState("");
  const searched = useSettledValue(search).trim();
  const found = useRecentConversations(
    entityType,
    entityId,
    open && offeringThreads && searched !== "",
    { nameOf, t, locale },
    searched,
  );
  useReplySubject(answering, anchorActivity, setSubject);
  const answered = answeringLineOf(
    answering,
    anchorRead,
    replying,
    t,
    locale,
    readerZone,
  );
  const showConversation = conversationShown({
    isChannelReply,
    answering,
    anchorRead,
    anchorUnresolved,
    conversation,
  });
  // A pending or failed read keeps the rail, so the record never looks as
  // though it had no history. So does older mail not read yet.
  const offered =
    offeringThreads &&
    (recent.pending ||
      recent.failed ||
      recent.more ||
      recent.conversations.length > 0);
  return {
    anchorRead,
    anchorActivity,
    conversation,
    anchorUnresolved,
    recent,
    listed: searched ? found : recent,
    search,
    setSearch,
    replying,
    answeringLine: answered.line,
    answeringWhen: answered.when,
    splitColumns: showConversation || offered,
  };
}

export type ComposeThread = ReturnType<typeof useComposeThread>;

// A link is evidence of involvement, never permission to add someone to To or Cc.
export function severalContacts(activity: Activity | undefined) {
  if (
    activity?.direction !== "outbound" ||
    activity.content_state === "withheld"
  )
    return false;
  const ids = activity.links
    ?.filter((link) => link.entity_type === "contact")
    .map((link) => link.entity_id);
  return new Set(ids).size > 1;
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowLeft } from "lucide-react";
import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { useT } from "../i18n";
import { problemMessageOf } from "../lib/problem";
import { AppLink } from "./applink";
import { useAwaitedArrivalFocus } from "./arrivalfocus";
import { Avatar } from "./atoms";
import type { AvatarKind } from "./avatarfallback";
import { EditableValue } from "./editablevalue";
import { useFieldEditor } from "./fieldeditdialog";
import { Heading } from "./heading";
import { NameDialog } from "./namedialog";
import { FlatPanelHeads } from "./panel";
import { RecordStory } from "./recordstory";
import type { TimelineEntry, TimelineGroup } from "./timelineentry";
import "./pagepane.css";
import "./recordview.css";

/** The way back to the page the reader came from, drawn over the page's head. */
export function RecordBack({
  href,
  label,
}: Readonly<{ href: string; label: string }>) {
  return (
    <div className="record-back">
      <AppLink className="link-button" href={href}>
        <ArrowLeft aria-hidden="true" />
        {label}
      </AppLink>
    </div>
  );
}

/** Renames the record from its name, in a dialog like any details value. */
export type RecordRename = Readonly<{
  // The field's own name ("Full name"), which the edit verb reads out.
  label: string;
  // The stored name. It may be blank where `name` draws a stand-in.
  value: string;
  canEdit: boolean;
  readOnlyReason?: string;
  onSave: (next: string) => Promise<void>;
  onEditingChange?: (editing: boolean) => void;
  onDirtyChange?: (dirty: boolean) => void;
}>;

export type RecordViewProps = Readonly<{
  name: string;
  // Absent keeps the name as plain text.
  rename?: RecordRename;
  // The record's own image for the mark, a company's resolved logo. Null or
  // absent draws the deterministic monogram, which is the floor for every
  // record type that has no image at all.
  avatarSrc?: string | null;
  // The linked company's logo, laid on the mark of a contact, lead or deal.
  avatarBadge?: string | null;
  // What the record is, drawn as the mark's silhouette when it has no image.
  avatarKind?: AvatarKind;
  // Who the record is, one fact per element: a contact's role and employer, a
  // deal's account and value. The head joins them on one line under the name.
  nameBadge?: ReactNode;
  // More facts for the same line, after `nameBadge`.
  subtitle?: ReactNode;
  // One quiet line under the pills for what is not identity. It holds the best
  // way in, an offer to link a match, or the project a deal delivers into.
  meta?: ReactNode;
  // A closing strip in the head (the contact's facts).
  badges?: ReactNode;
  // The record's state as pills: warmth, last touch, owner.
  pulse?: ReactNode;
  // The newest unanswered thing they sent, as one line under the pills, on
  // the tabs whose feed does not lead with it.
  latest?: ReactNode;
  // The record's verbs, in the head under the pills.
  actions?: ReactNode;
  // The record's own id, which keys its mark. Every list row and card drawing
  // this record passes the same key, so the head wears the same tone.
  identity: string;
  // Full-width content over the feed that describes the whole record: its
  // readings, its stepper, the sentence that refuses an edit.
  band?: ReactNode;
  // The details under the head, in the left card. Absent draws the head alone.
  aside?: ReactNode;
  // The bar that chooses which part of the record the feed shows.
  tabs?: ReactNode;
  // The entries, or undefined when this view has NO timeline at all. The
  // distinction is the same one every card on a record page keeps: absent is
  // not empty. `[]` renders the section with its honest "nothing logged yet";
  // undefined omits the section, for a view whose body is not a history.
  timeline?: TimelineEntry[];
  // When set, the timeline renders CONVERSATIONS rather than messages. The
  // flat list stays the default: a contact's timeline is a handful of rows and
  // grouping it would collapse events that were never one.
  timelineGroups?: readonly TimelineGroup[];
  onOpenThread?: (threadKey: string) => void;
  // Controls above the timeline list (filters), and below it (load more).
  timelineHeader?: ReactNode;
  timelineFooter?: ReactNode;
  // Replaces the timeline list, e.g. a "not available" note, so the section
  // does not draw an empty list that reads as "no activity".
  timelineNotice?: ReactNode;
  // The id the timeline section carries, so a reading's door can scroll to the
  // record's story (lib/reveal) rather than route.
  timelineAnchorId?: string;
  zone: string;
  children?: ReactNode;
}>;

/**
 * The record as two cards. On the left, who the record is, over its details:
 * a profile panel of its mark, name, lines, pills and verbs. On the right, the
 * tabs over the open tab's feed. The DOM runs in the order the cards are
 * drawn, so the page's one `h1` is read before the feed.
 *
 * The details sit beside the feed and hold still while a long tab scrolls.
 * They fold above it once the row has no room for both cards.
 */
export function RecordView({
  aside,
  tabs,
  band,
  children,
  zone,
  timeline,
  timelineGroups,
  onOpenThread,
  timelineHeader,
  timelineFooter,
  timelineNotice,
  timelineAnchorId,
  ...head
}: RecordViewProps) {
  const t = useT();
  const details = usePublishedColumnHeight();
  return (
    <div className="record-split">
      <div className="record-split-row">
        <div className="page-pane record-split-details" ref={details}>
          <RecordHead {...head} />
          {aside && (
            <aside className="record-aside" aria-label={t("record.context")}>
              {aside}
            </aside>
          )}
        </div>
        <div className="page-pane record-split-sheet">
          {tabs && (
            <div className="record-split-tabs" data-testid="record-tabs">
              {tabs}
            </div>
          )}
          <div className="record-split-feed arrive-stack">
            {band && <div className="record-band">{band}</div>}
            {/* Every pane in the feed is a section of one sheet, so each title
                stands at one size beside its verbs. */}
            <FlatPanelHeads value>{children}</FlatPanelHeads>
            {timeline && (
              <RecordStory
                timeline={timeline}
                timelineGroups={timelineGroups}
                onOpenThread={onOpenThread}
                timelineHeader={timelineHeader}
                timelineFooter={timelineFooter}
                timelineNotice={timelineNotice}
                timelineAnchorId={timelineAnchorId}
                zone={zone}
              />
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

// The details column's height as `--detailsH`, which its sticky offset reads
// to hold a column taller than the scroller by its bottom edge (recordview.css).
function usePublishedColumnHeight() {
  const column = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const element = column.current;
    if (element === null || typeof ResizeObserver === "undefined") {
      return;
    }
    const publish = () =>
      element.style.setProperty("--detailsH", `${element.offsetHeight}px`);
    publish();
    const observer = new ResizeObserver(publish);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return column;
}

function RecordHead({
  name,
  rename,
  avatarSrc,
  avatarBadge,
  avatarKind,
  nameBadge,
  subtitle,
  meta,
  pulse,
  latest,
  badges,
  actions,
  identity,
}: Pick<
  RecordViewProps,
  | "name"
  | "rename"
  | "avatarSrc"
  | "avatarBadge"
  | "avatarKind"
  | "nameBadge"
  | "subtitle"
  | "meta"
  | "pulse"
  | "latest"
  | "badges"
  | "actions"
  | "identity"
>) {
  return (
    <header className="panel record-split-head">
      <Avatar
        name={name}
        identity={identity}
        src={avatarSrc}
        badge={avatarBadge}
        kind={avatarKind}
        size="xl"
      />
      {rename ? (
        <RecordName name={name} rename={rename} />
      ) : (
        <RecordTitle name={name}>{name}</RecordTitle>
      )}
      {(nameBadge || subtitle) && (
        <div className="record-split-lines">
          {nameBadge}
          {subtitle}
        </div>
      )}
      {pulse && <div className="record-split-pills">{pulse}</div>}
      {meta && <div className="record-split-meta">{meta}</div>}
      {latest && <div className="record-split-latest">{latest}</div>}
      {actions && <div className="record-split-verbs">{actions}</div>}
      {badges && <div className="record-split-foot">{badges}</div>}
    </header>
  );
}

// A record a press just opened, such as a create, takes focus on its name.
function RecordTitle({
  name,
  children,
}: Readonly<{ name: string; children: ReactNode }>) {
  const title = useAwaitedArrivalFocus<HTMLHeadingElement>();
  return (
    <Heading
      size="large"
      as="h1"
      className="record-split-name arrival-focus"
      ref={title}
      tabIndex={-1}
      title={name}
      aria-label={name}
    >
      {children}
    </Heading>
  );
}

// The h1 holds the name's edit pill and is named by the record, not by the
// pill's verb.
function RecordName({
  name,
  rename,
}: Readonly<{ name: string; rename: RecordRename }>) {
  const t = useT();
  const { open, editing } = useFieldEditor(
    rename.canEdit,
    rename.onEditingChange,
  );
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const save = async (next: string) => {
    setPending(true);
    setProblem(null);
    try {
      await rename.onSave(next);
      editing(false);
    } catch (err) {
      setProblem(problemMessageOf(err, t));
    } finally {
      setPending(false);
    }
  };
  return (
    <>
      {rename.canEdit ? (
        <div className="record-split-rename">
          <RecordTitle name={name}>
            <EditableValue
              editLabel={t("inlineChoice.change", { field: rename.label })}
              placeholder={
                <span className="record-split-name-text">{name}</span>
              }
              onEdit={() => {
                setProblem(null);
                editing(true);
              }}
            >
              {rename.value && (
                <span className="record-split-name-text">{rename.value}</span>
              )}
            </EditableValue>
          </RecordTitle>
        </div>
      ) : (
        <RecordTitle name={name}>{name}</RecordTitle>
      )}
      <NameDialog
        open={open}
        onClose={() => editing(false)}
        title={rename.label}
        label={rename.label}
        initial={rename.value}
        confirmLabel={t("record.save")}
        pending={pending}
        problem={problem}
        onDirtyChange={rename.onDirtyChange}
        onSave={(next) => void save(next)}
      />
    </>
  );
}

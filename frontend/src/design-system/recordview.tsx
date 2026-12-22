// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowLeft } from "lucide-react";
import {
  type ReactNode,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { useT } from "../i18n";
import { problemMessageOf } from "../lib/problem";
import { usePhoneViewport } from "../lib/viewport";
import { AppLink } from "./applink";
import { useAwaitedArrivalFocus } from "./arrivalfocus";
import { Avatar } from "./atoms";
import type { AvatarKind } from "./avatarfallback";
import { ExpanderChevron } from "./disclosure";
import { EditableValue } from "./editablevalue";
import { useFieldEditor } from "./fieldeditdialog";
import { useFocusHandBack } from "./fold";
import { Heading } from "./heading";
import { IconAction } from "./iconaction";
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
  // A save elsewhere on the record holds the name; see `EditableValue`.
  paused?: boolean;
  readOnlyReason?: string;
  onSave: (next: string) => Promise<void>;
  onEditingChange?: (editing: boolean) => void;
  onDirtyChange?: (dirty: boolean) => void;
}>;

// A page with tabs says whether its Overview is open: on a phone every other tab
// folds the head. A page with one body has its Overview open.
type RecordTabStrip =
  // The bar that chooses which part of the record the feed shows.
  | Readonly<{ tabs: ReactNode; overviewOpen: boolean }>
  | Readonly<{ tabs?: undefined; overviewOpen?: undefined }>;

type RecordParts = Readonly<{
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
  // The newest unanswered thing they sent, as one line of the head, on the tabs
  // whose feed does not lead with it.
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

export type RecordViewProps = RecordParts & RecordTabStrip;

/**
 * The record as two cards, its details beside the tabs' feed. The DOM runs in
 * the order they are drawn, so the page's one `h1` is read before the feed.
 */
export function RecordView({
  aside,
  tabs,
  overviewOpen,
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
  const fold = useHeadFold(head.identity, overviewOpen === false, {
    pulse: head.pulse,
    meta: head.meta,
    badges: head.badges,
    aside,
  });
  return (
    <div className="record-split">
      <div className="record-split-row">
        <div className="page-pane record-split-details" ref={details}>
          <RecordHead {...head} fold={fold} />
          <FoldingPart
            as="aside"
            part="aside"
            fold={fold}
            className="record-aside"
            label={t("record.context")}
          >
            {aside}
          </FoldingPart>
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

const FOLDING_PARTS = ["pulse", "meta", "badges", "aside"] as const;
type FoldingPartName = (typeof FOLDING_PARTS)[number];

type HeadFold = Readonly<{
  foldable: boolean;
  folded: boolean;
  toggle: () => void;
  idOf: (part: FoldingPartName) => string;
  /** The ids of the parts this record draws, for the chevron's `aria-controls`. */
  controls: string;
}>;

// A part with no content draws nothing, so the chevron must not name it.
const draws = (content: ReactNode) => Boolean(content);

// Not `useFold`: it moves the height over time, and the tab strip reads its
// place in the commit that changes the tab.
function useHeadFold(
  identity: string,
  pastOverview: boolean,
  parts: Readonly<Record<FoldingPartName, ReactNode>>,
): HeadFold {
  const phone = usePhoneViewport();
  const headId = useId();
  const [head, setHead] = useState({ identity, opened: false });
  if (head.identity !== identity) {
    setHead({ identity, opened: false });
  }
  const idOf = (part: FoldingPartName) => `${headId}-${part}`;
  const drawn = FOLDING_PARTS.filter((part) => draws(parts[part]));
  const foldable = phone && pastOverview && drawn.length > 0;
  return {
    foldable,
    folded: foldable && !head.opened,
    toggle: () => setHead({ identity, opened: !head.opened }),
    idOf,
    controls: drawn.map(idOf).join(" "),
  };
}

// Hidden, not unmounted: a refused verb takes its reason from a pill in here.
// A hidden element still describes the control that points at it.
function FoldingPart({
  as: Part = "div",
  part,
  fold,
  className,
  label,
  children,
}: Readonly<{
  as?: "div" | "aside";
  part: FoldingPartName;
  fold: HeadFold;
  className: string;
  label?: string;
  children: ReactNode;
}>) {
  const id = fold.idOf(part);
  useFocusHandBack(id, !fold.folded);
  if (!draws(children)) {
    return null;
  }
  return (
    <Part id={id} className={className} aria-label={label} hidden={fold.folded}>
      {children}
    </Part>
  );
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
  fold,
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
> &
  Readonly<{ fold: HeadFold }>) {
  const { folded } = fold;
  const newest = latest && (
    <div key="latest" className="record-split-latest">
      {latest}
    </div>
  );
  return (
    <header
      className="panel record-split-head"
      data-folded={folded || undefined}
    >
      <Avatar
        name={name}
        identity={identity}
        src={avatarSrc}
        badge={avatarBadge}
        kind={avatarKind}
        size={folded ? "md" : "xl"}
      />
      {rename ? (
        <RecordName name={name} rename={rename} compact={folded} />
      ) : (
        <RecordTitle name={name} compact={folded}>
          {name}
        </RecordTitle>
      )}
      {fold.foldable && <HeadChevron fold={fold} />}
      {(nameBadge || subtitle) && (
        <div className="record-split-lines">
          {nameBadge}
          {subtitle}
        </div>
      )}
      <FoldingPart part="pulse" fold={fold} className="record-split-pills">
        {pulse}
      </FoldingPart>
      <FoldingPart part="meta" fold={fold} className="record-split-meta">
        {meta}
      </FoldingPart>
      {/* Two places, not one moved by CSS: the keyboard meets it where it stands.
          Its key keeps its state across them. */}
      {!folded && newest}
      {actions && <div className="record-split-verbs">{actions}</div>}
      {folded && newest}
      <FoldingPart part="badges" fold={fold} className="record-split-foot">
        {badges}
      </FoldingPart>
    </header>
  );
}

function HeadChevron({ fold }: Readonly<{ fold: HeadFold }>) {
  const t = useT();
  return (
    <div className="record-split-chevron">
      <IconAction
        label={t("record.head.details")}
        icon={<ExpanderChevron />}
        inline
        disclosure={{ expanded: !fold.folded, controls: fold.controls }}
        onClick={fold.toggle}
      />
    </div>
  );
}

// A record a press just opened, such as a create, takes focus on its name.
function RecordTitle({
  name,
  compact,
  children,
}: Readonly<{ name: string; compact: boolean; children: ReactNode }>) {
  const title = useAwaitedArrivalFocus<HTMLHeadingElement>();
  return (
    <Heading
      size={compact ? "medium" : "large"}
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
  compact,
}: Readonly<{ name: string; rename: RecordRename; compact: boolean }>) {
  const t = useT();
  const { open, editing } = useFieldEditor(
    rename.canEdit && !rename.paused,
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
          <RecordTitle name={name} compact={compact}>
            <EditableValue
              editLabel={t("inlineChoice.change", { field: rename.label })}
              placeholder={
                <span className="record-split-name-text">{name}</span>
              }
              paused={rename.paused}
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
        <RecordTitle name={name} compact={compact}>
          {name}
        </RecordTitle>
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

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { X } from "lucide-react";
import type { ReactNode } from "react";
import { useCallback, useRef, useState } from "react";
import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { Button } from "../design-system/atoms";
import { useFocusHandoff } from "../design-system/focushandoff";
import { Panel, PanelBody } from "../design-system/panel";
import { TagPill } from "../design-system/tagpill";
import { useTooltip } from "../design-system/tooltip";
import { formatDateAbbrev, formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import type { RecordTag, TaggableType, TagRestore } from "../lib/tags.queries";
import {
  useRecordTags,
  useRemoveTag,
  useRestoreTag,
} from "../lib/tags.queries";
import type { PickedTag } from "./bulktag";
import { ContactsTagOffer, EmployerTagOffer } from "./tagfollow";
import { AddTagPicker } from "./tagpicker";
import "./tagspanel.css";
import { useUndoableRemoval } from "../lib/undoableremoval";
import { useViewerZone } from "../lib/viewerzone";

/**
 * The tags on one record — the same component on a contact, a company and a
 * deal, because a tag reads the same on all three and three panels would drift.
 *
 * Four visible, then "+N more". A record with twenty tags would otherwise push
 * everything below it off the screen, and the rail is where a reader looks for
 * the things they can act on rather than for a full inventory.
 *
 * The panel carries its own add verb rather than leaving it to each host, so a
 * record type cannot ship with tags a reader can see and no way to add one.
 */
const VISIBLE_TAGS = 4;

type TagsPanelProps = Readonly<{
  entityType: TaggableType;
  entityID: string;
  /** Drawn as the body of a section something else names, rather than as a
   * panel of its own: the details column's one pane carries the tags as one
   * of its named slices. */
  bare?: boolean;
  /** Whether this reader may change the record. Applying a tag writes to the
   * RECORD, so a reader who may only look at it sees the words and no verbs. */
  canEdit: boolean;
  /** A contact's current company, which a tag just applied here is offered to. */
  employer?: components["schemas"]["ContactEmployer"];
}>;

/**
 * An archived record is closed to reads of what hangs off it, and the server
 * answers not-found for its tag list. The panel draws nothing and asks nothing
 * rather than show "no tags" for a record it cannot read.
 */
export function TagsPanel({
  archived = false,
  ...props
}: TagsPanelProps & Readonly<{ archived?: boolean }>) {
  if (archived) {
    return null;
  }
  return <LiveTagsPanel {...props} />;
}

function LiveTagsPanel({
  entityType,
  entityID,
  canEdit,
  bare = false,
  employer,
}: TagsPanelProps) {
  const t = useT();
  const { locale } = useLocale();
  const [expanded, setExpanded] = useState(false);
  const [applied, setApplied] = useState<PickedTag | null>(null);
  // Where focus lands once a pill is gone: around Add tag, which stays
  // mounted even after the last tag goes.
  const actions = useRef<HTMLDivElement>(null);
  const focusLanding = useCallback(() => actions.current, []);
  const read = useRecordTags(entityType, entityID);

  // The frame stands while the read is in flight. This panel sits in the record
  // rail beside cards that keep their own frames as the composite read arrives,
  // and a card that appears only once its request lands makes the column reflow
  // under the reader's cursor. A failed read draws nothing: there is no honest
  // thing to say about a record's tags when the answer never came, and an empty
  // strip would claim it carries none.
  if (read.isError) {
    return null;
  }
  if (read.isPending) {
    return (
      <TagsFrame title={t("tags.panelTitle")} bare={bare}>
        <p className="tagspanel-note">{t("tags.loading")}</p>
      </TagsFrame>
    );
  }

  // Withheld is not empty. A caller who may read the record but not the
  // vocabulary is told the words are hidden — saying "no tags" would state a
  // fact about the record that nobody established.
  if (read.data.withheld) {
    return (
      <TagsFrame title={t("tags.panelTitle")} bare={bare}>
        <p className="tagspanel-note">{t("tags.withheld")}</p>
      </TagsFrame>
    );
  }

  // Default the list rather than trusting it. The contract makes `data`
  // required, so an answer without one is a server or a stub that disagrees
  // with the contract — and reading `.slice` off undefined takes the whole
  // RECORD PAGE down, not just this panel. A tag strip is not worth that.
  const tags = read.data.data ?? [];
  const visible = expanded ? tags : tags.slice(0, VISIBLE_TAGS);
  const hidden = tags.length - visible.length;

  return (
    <TagsFrame title={t("tags.panelTitle")} bare={bare}>
      {/* A bare host already says "Tags" beside Add tag, so only a card of its
          own teaches what tags are for. */}
      {tags.length === 0 && !bare && (
        <div className="tagspanel-empty">
          <p className="tagspanel-empty-title">{t("tags.emptyTitle")}</p>
          <p className="tagspanel-note">{t("tags.emptyBody")}</p>
        </div>
      )}
      {(tags.length > 0 || canEdit) && (
        <div className="tagspanel-set">
          {visible.map((tag) => (
            <TagOnRecord
              key={tag.tag_id}
              tag={tag}
              entityType={entityType}
              entityID={entityID}
              canEdit={canEdit}
              focusLanding={focusLanding}
            />
          ))}
          {hidden > 0 && (
            <Button variant="ghost" onClick={() => setExpanded(true)}>
              {t("tags.more", { count: formatNumber(hidden, locale) })}
            </Button>
          )}
          {expanded && tags.length > VISIBLE_TAGS && (
            <Button variant="ghost" onClick={() => setExpanded(false)}>
              {t("tags.showLess")}
            </Button>
          )}
          {canEdit && (
            <div className="tagspanel-actions" ref={actions} tabIndex={-1}>
              <AddTagPicker
                entityType={entityType}
                entityID={entityID}
                current={tags}
                onApplied={setApplied}
              />
            </div>
          )}
        </div>
      )}
      {applied && (
        <div className="tagspanel-offer">
          <TagFollowOffer
            key={applied.id}
            entityType={entityType}
            entityID={entityID}
            employer={employer}
            tag={applied}
            // Late, it must not close the offer of a tag applied since.
            onClose={() =>
              setApplied((latest) => (latest === applied ? null : latest))
            }
          />
        </div>
      )}
    </TagsFrame>
  );
}

/** The offer to carry a word just applied to the record's company or its contacts. */
function TagFollowOffer({
  entityType,
  entityID,
  employer,
  tag,
  onClose,
}: Readonly<{
  entityType: TaggableType;
  entityID: string;
  employer?: components["schemas"]["ContactEmployer"];
  tag: PickedTag;
  onClose: () => void;
}>) {
  if (entityType === "contact" && employer) {
    return (
      <EmployerTagOffer
        key={employer.company_id}
        employer={employer}
        tag={tag}
        onClose={onClose}
      />
    );
  }
  if (entityType === "company") {
    return (
      <ContactsTagOffer companyID={entityID} tag={tag} onClose={onClose} />
    );
  }
  return null;
}

/**
 * The frame around the tags: a rail card, the same as every card beside it.
 *
 * The contact rail once drew these as a bare headed section instead. It sat
 * between two cards — the correspondence control above, recent activity below —
 * so the one section in the column read as unstyled rather than as a deliberate
 * second shape.
 */
function TagsFrame({
  title,
  bare,
  children,
}: Readonly<{
  title: string;
  bare: boolean;
  children: ReactNode;
}>) {
  // Bare is the set alone, for a host that already frames it: a row of the
  // record's Details card, where the card's own padding and the row's label
  // are the frame.
  if (bare) {
    return <>{children}</>;
  }
  return (
    <Panel title={title}>
      <PanelBody>{children}</PanelBody>
    </Panel>
  );
}

/**
 * One tag on one record: the word, and the cross that takes it off.
 *
 * The two are different things. Clicking the word goes to the tag: everything
 * else carrying it. The cross acts on this record alone, which is the
 * distinction a reader has to be able to make before they remove something.
 */
function TagOnRecord({
  tag,
  entityType,
  entityID,
  canEdit,
  focusLanding,
}: Readonly<{
  tag: RecordTag;
  entityType: TaggableType;
  entityID: string;
  canEdit: boolean;
  focusLanding: () => HTMLElement | null;
}>) {
  const t = useT();
  const combo = useRef<HTMLSpanElement | null>(null);
  const remove = useTagRemoval(entityType, entityID, tag);
  useFocusHandoff(combo, focusLanding);
  return (
    <span className="tagspanel-combo" ref={combo}>
      <TagLink tag={tag} />
      {/* The toast's Undo restores the tagging as it was assigned. */}
      {canEdit && (
        <button
          type="button"
          className="tagspanel-remove"
          aria-label={t("tags.removeTag", { name: tag.name })}
          aria-disabled={remove.isPending || undefined}
          onClick={() => {
            if (!remove.isPending) {
              remove.mutate(tag.tag_id);
            }
          }}
        >
          <X aria-hidden />
        </button>
      )}
    </span>
  );
}

/** The word as a link to the tag, with who applied it here and when on hover and focus. */
function TagLink({ tag }: Readonly<{ tag: RecordTag }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  // Intl throws on an unparseable date, and a server out of step may send one.
  const stamped = !Number.isNaN(Date.parse(tag.assigned_at));
  const who = tag.assigned_by?.display_name;
  const when = stamped ? formatDateAbbrev(tag.assigned_at, locale, zone) : "";
  const added = who
    ? stamped
      ? t("tags.addedBy", { who, when })
      : t("tags.addedByUndated", { who })
    : stamped
      ? t("tags.addedOn", { when })
      : "";
  const provenance = useTooltip<HTMLAnchorElement>(added);
  return (
    <AppLink
      ref={provenance.ref}
      className="tagspanel-open"
      href={`#/tags/${tag.tag_id}`}
      {...(added ? provenance.trigger : undefined)}
    >
      <TagPill name={tag.name} tone={tag.color} archived={tag.archived} />
      {provenance.tip}
    </AppLink>
  );
}

function useTagRemoval(
  entityType: TaggableType,
  entityID: string,
  tag: RecordTag,
) {
  const t = useT();
  const toasts = useUndoableRemoval<TagRestore>({
    removed: t("tags.removed", { name: tag.name }),
    restored: t("tags.restored", { name: tag.name }),
  });
  const restore = useRestoreTag(entityType, entityID, toasts.restored);
  // The server refuses to put back a retired tag, so its removal offers no Undo.
  return useRemoveTag(
    entityType,
    entityID,
    toasts.removed((handle) => restore.mutate(handle), !tag.archived),
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Plus } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { Button } from "../design-system/atoms";
import {
  ListPopover,
  type ListPopoverOption,
} from "../design-system/listpopover";
import { TagPill } from "../design-system/tagpill";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { useCan, useCanWrite } from "../lib/capability";
import { problemMessageOf } from "../lib/problem";
import type { RecordTag, TaggableType } from "../lib/tags.queries";
import {
  TagNotAppliedError,
  useApplyTag,
  useCreateAndApplyTag,
  useTagVocabulary,
} from "../lib/tags.queries";
import { AddToShortlistDialog, useMayAddToShortlist } from "./addtoshortlist";
import type { PickedTag } from "./bulktag";
import "./tagpicker.css";
import { CreateTagWay, TagListFooter, useEmptyTagWords } from "./tagwayforward";

/**
 * The add-tag verb: pick a word the workspace already has.
 *
 * The vocabulary is governed: only Admin and Ops coin a word (#3660). So what
 * a typed word that matches nothing offers depends on the seat:
 * - a seat that may create tags gets "Create tag {name}", which coins the word
 *   and puts it on this record in one step, without a trip to Settings;
 * - every other seat is told who can add one, and is offered a Shortlist for
 *   a group of records only they need, named with the word they typed.
 *
 * The footer says the same whatever the box holds, because a reader who
 * scrolls a short list and closes it never types the word that would tell
 * them the list can grow.
 */
export function AddTagPicker({
  entityType,
  entityID,
  current,
  onApplied,
}: Readonly<{
  entityType: TaggableType;
  entityID: string;
  /** What the record already carries, so the list can say so rather than
   * offering a word twice and answering the second try with a conflict. */
  current: readonly RecordTag[];
  /** Told which word landed, so the host can offer to carry it further. */
  onApplied?: (tag: PickedTag) => void;
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  // Read on opening: the verb sits on every record a seat may write, and most
  // visits never open it.
  const vocabulary = useTagVocabulary(open);
  const toast = useToast();
  const mark = useRef<SVGSVGElement>(null);
  const refusalText = (error: Error) =>
    error instanceof TagNotAppliedError
      ? t("tags.createdNotApplied", {
          name: error.tagName,
          reason: problemMessageOf(error.cause, t),
        })
      : problemMessageOf(error, t);
  // The list shows a refusal itself, unless the dialog holding this picker has
  // closed, or is playing its exit, by the time the server answers.
  const refused = (error: Error) => {
    if (!mark.current || mark.current.closest("[inert]")) {
      toast.show(refusalText(error), { tone: "danger", sticky: true });
    }
  };
  const apply = useApplyTag(entityType, entityID, refused);
  const create = useCreateAndApplyTag(entityType, entityID, refused);
  const canCreate = useCan("tag", "create");
  const emptyWords = useEmptyTagWords(vocabulary, canCreate);
  // This way out always creates the Shortlist, then adds the record to it.
  const mayAdd = useMayAddToShortlist();
  const mayCreate = useCanWrite("list", "create");
  const canShortlist = mayAdd && mayCreate;
  // The name a new Shortlist opens with, once the reader takes that way out.
  const [shortlistName, setShortlistName] = useState<string | null>(null);
  const writing = apply.isPending || create.isPending;
  const failure = create.error ?? apply.error;

  const applied = useMemo(
    () => new Set(current.map((tag) => tag.tag_id)),
    [current],
  );
  // The whole vocabulary, in the server's order: a "recently used" section
  // would need a per-seat history nothing records yet.
  const options = useMemo(
    () =>
      vocabulary.data?.tags.map((tag): ListPopoverOption => {
        const already = applied.has(tag.id);
        return {
          id: tag.id,
          name: tag.name,
          face: <TagPill name={tag.name} tone={tag.color} />,
          hint: already ? t("tags.alreadyAdded") : undefined,
          disabled: already,
        };
      }),
    [vocabulary.data, applied, t],
  );

  // A refused apply leaves the word in the vocabulary, where the list now
  // offers it to pick again.
  const createAndApply = (name: string, done: () => void) => {
    apply.reset();
    create.mutate(name, {
      onSuccess: (tag) => {
        done();
        onApplied?.({ id: tag.id, name: tag.name });
      },
    });
  };

  return (
    <>
      <ListPopover
        label={
          <>
            <Plus ref={mark} aria-hidden /> {t("tags.add")}
          </>
        }
        title={t("tags.add")}
        searchLabel={t("tags.pickerLabel")}
        open={open}
        onOpenChange={(next) => {
          // Held open while the write is out, so its refusal has somewhere to land.
          if (!next && writing) {
            return;
          }
          setOpen(next);
          // A refusal belongs to the attempt it answered, not to the next opening.
          if (!writing) {
            apply.reset();
            create.reset();
          }
        }}
        options={vocabulary.isError ? [] : options}
        empty={emptyWords.empty}
        none={emptyWords.none}
        emptyAction={
          vocabulary.isError
            ? undefined
            : (term, done) =>
                canCreate ? (
                  <CreateTagWay
                    term={term}
                    disabled={writing}
                    onCreate={() => createAndApply(term, done)}
                  />
                ) : (
                  canShortlist && (
                    <Button
                      className="tagpicker-way"
                      variant="link"
                      onClick={() => {
                        done();
                        setShortlistName(term);
                      }}
                    >
                      {t("tags.shortlistInstead")}
                    </Button>
                  )
                )
        }
        pending={writing}
        error={failure ? refusalText(failure) : undefined}
        onPick={(option, done) => {
          create.reset();
          apply.mutate(option.id, {
            onSuccess: () => {
              done();
              onApplied?.({ id: option.id, name: option.name });
            },
          });
        }}
        footer={
          <TagListFooter
            canCreate={canCreate}
            truncated={vocabulary.data?.truncated ?? false}
          />
        }
      />
      {shortlistName !== null && (
        <AddToShortlistDialog
          entityType={entityType}
          entityId={entityID}
          newName={shortlistName}
          onClose={() => setShortlistName(null)}
        />
      )}
    </>
  );
}

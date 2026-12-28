// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// "Add tag" and "Remove tag" over a selection, as rows of the bulk bar's More
// menu. A pick in either list is the verb. The bulk dialog previews and
// confirms it like any other bulk change.

import { type ReactNode, useMemo, useState } from "react";
import {
  ListPopover,
  type ListPopoverOption,
} from "../design-system/listpopover";
import { useActionGlyph } from "../design-system/menurows";
import { useCloseOverflowMenu } from "../design-system/overflowmenu";
import { TagPill } from "../design-system/tagpill";
import { useT } from "../i18n";
import { useCan } from "../lib/capability";
import { problemMessageOf } from "../lib/problem";
import { useCreateOrFindTag, useTagVocabulary } from "../lib/tags.queries";
import { CreateTagWay, TagListFooter, useEmptyTagWords } from "./tagwayforward";

export type PickedTag = Readonly<{ id: string; name: string }>;

type TagVerb = "add_tag" | "remove_tag";

/**
 * The two tag verbs, each a list of the workspace's live tags, the one the
 * record picker shows. Adding offers the same way forward when a word is
 * missing: a seat that may coin a word creates it, and it is the pick.
 */
export function TagVerbs({
  reasonId,
  onPick,
}: Readonly<{
  /** The bar's sentence saying why tagging is refused, when it is. */
  reasonId?: string;
  onPick: (verb: TagVerb, tag: PickedTag) => void;
}>) {
  const t = useT();
  const addGlyph = useActionGlyph("addTag");
  const removeGlyph = useActionGlyph("removeTag");
  return (
    <>
      <TagList
        verb="add_tag"
        face={
          <>
            {addGlyph}
            {t("bulk.addTag")}
          </>
        }
        reasonId={reasonId}
        onPick={onPick}
      />
      <TagList
        verb="remove_tag"
        face={
          <>
            {removeGlyph}
            {t("bulk.removeTag")}
          </>
        }
        reasonId={reasonId}
        onPick={onPick}
      />
    </>
  );
}

function TagList({
  verb,
  face,
  reasonId,
  onPick,
}: Readonly<{
  verb: TagVerb;
  face: ReactNode;
  reasonId?: string;
  onPick: (verb: TagVerb, tag: PickedTag) => void;
}>) {
  const t = useT();
  const closeMenu = useCloseOverflowMenu();
  const [open, setOpen] = useState(false);
  const vocabulary = useTagVocabulary();
  const create = useCreateOrFindTag();
  // A tag no record carries yet has nothing to take off.
  const canCreate = useCan("tag", "create") && verb === "add_tag";
  const emptyWords = useEmptyTagWords(vocabulary, canCreate);
  const options = useMemo(
    () =>
      vocabulary.data?.tags.map(
        (tag): ListPopoverOption => ({
          id: tag.id,
          name: tag.name,
          face: <TagPill name={tag.name} tone={tag.color} />,
        }),
      ),
    [vocabulary.data],
  );
  const picked = (tag: PickedTag, done: () => void) => {
    done();
    closeMenu();
    onPick(verb, tag);
  };
  return (
    <ListPopover
      label={face}
      title={t("bulk.tag")}
      searchLabel={t("tags.pickerLabel")}
      reasonId={reasonId}
      open={open}
      onOpenChange={(next) => {
        if (!next && create.isPending) {
          return;
        }
        setOpen(next);
        if (!create.isPending) {
          create.reset();
        }
      }}
      options={vocabulary.isError ? [] : options}
      empty={emptyWords.empty}
      none={emptyWords.none}
      emptyAction={
        canCreate && !vocabulary.isError
          ? (term, done) => (
              <CreateTagWay
                term={term}
                disabled={create.isPending}
                onCreate={() =>
                  create.mutate(term, {
                    onSuccess: (tag) =>
                      picked({ id: tag.id, name: tag.name }, done),
                  })
                }
              />
            )
          : undefined
      }
      pending={create.isPending}
      error={create.error ? problemMessageOf(create.error, t) : undefined}
      onPick={(option, done) =>
        picked({ id: option.id, name: option.name }, done)
      }
      footer={
        <TagListFooter
          canCreate={canCreate}
          truncated={vocabulary.data?.truncated ?? false}
        />
      }
    />
  );
}

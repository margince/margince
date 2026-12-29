// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// "Add to Shortlist" over a selection, a row of the bulk bar's More menu. The
// pick is one of the Shortlists this reader looks after. The bulk dialog then
// previews and confirms it like any other bulk change. Absent while lists are
// switched off.

import { ListPopover } from "../design-system/listpopover";
import { useActionGlyph } from "../design-system/menurows";
import { useCloseOverflowMenu } from "../design-system/overflowmenu";
import { useT } from "../i18n";
import {
  type ListRecordType,
  useLists,
  useListsAvailable,
} from "../lib/lists.queries";

export function ShortlistVerb({
  recordType,
  reasonId,
  exclude,
  onPick,
}: Readonly<{
  recordType: ListRecordType;
  /** The bar's sentence saying why a Shortlist change is refused, when it is. */
  reasonId?: string;
  /** A Shortlist not to offer: the one the rows are already shown on. */
  exclude?: string;
  onPick: (list: Readonly<{ id: string; name: string }>) => void;
}>) {
  const t = useT();
  const glyph = useActionGlyph("addToShortlist");
  const closeMenu = useCloseOverflowMenu();
  const available = useListsAvailable();
  const shortlists = useLists(
    { entityType: recordType, listType: "static" },
    available,
  );
  const editable = (shortlists.data?.data ?? []).filter(
    (list) => list.can_edit && !list.archived_at && list.id !== exclude,
  );
  if (!available || editable.length === 0) {
    return null;
  }
  return (
    <ListPopover
      label={
        <>
          {glyph}
          {t("bulk.addToShortlist")}
        </>
      }
      title={t("bulk.addToShortlist")}
      searchLabel={t("lists.pickShortlist")}
      reasonId={reasonId}
      options={editable.map((list) => ({ id: list.id, name: list.name }))}
      onPick={(list, done) => {
        done();
        closeMenu();
        onPick({ id: list.id, name: list.name });
      }}
    />
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The library's rows and the words a list is described by: its kind, its
// health, what it gained since the last visit, and how many records it holds
// that this reader can see. Every saved view and list shares one table, so a
// view and a list read alike wherever they sit.

import { AppLink } from "../../design-system/applink";
import { Badge, OverflowMenu } from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import {
  useTruncationTooltip,
  useTruncationTooltipAround,
} from "../../design-system/tooltip";
import {
  type Visibility,
  VisibilityBadge,
} from "../../design-system/visibility";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import {
  RECORDS_COUNT_LABEL,
  useTabWords,
  viewOf,
} from "../../lib/filtersaddress";
import { labelFor, valueFor } from "../../lib/labelfor";
import { leadsOpeningFilters } from "../../lib/leads.address";
import type { List, ListRecordType } from "../../lib/lists.queries";
import { useMe } from "../../lib/session";
import { EditFilterAction, mayEditFilter } from "./filterlistedit";
import {
  hrefOf,
  isArchived,
  keyOf,
  type LibraryGroup,
  type LibraryItem,
  nameOf,
  typeOf,
} from "./library";
import { TypeGlyph } from "./librarykinds";
import { useListAudience } from "./listsharing";
import { DeleteViewAction, RenameViewAction } from "./viewactions";
import "./library.css";

/** A list's record type, in the reader's words. */
export const RECORD_TYPE_LABEL: Record<ListRecordType, MessageKey> = {
  contact: "lists.type.contact",
  company: "lists.type.company",
  deal: "lists.type.deal",
  lead: "lists.type.lead",
  project: "lists.type.project",
};

/**
 * What a list is, in the reader's words rather than the wire's. A Live List
 * keeps itself current, so it wears info's tint. `quiet` drops its breathing
 * dot in a row, where nothing else moves, and wraps a long label.
 */
export function ListKindBadge({
  list,
  quiet = false,
}: Readonly<{ list: Pick<List, "list_type">; quiet?: boolean }>) {
  const t = useT();
  if (list.list_type !== "dynamic") {
    return quiet ? (
      <Badge job="category" wrap>
        {t("lists.kind.shortlist")}
      </Badge>
    ) : (
      <Badge>{t("lists.kind.shortlist")}</Badge>
    );
  }
  return quiet ? (
    <Badge job="category" tone="info" wrap>
      {t("lists.kind.live")}
    </Badge>
  ) : (
    <Badge tone="info" live>
      {t("lists.kind.live")}
    </Badge>
  );
}

/** A list that needs somebody, said on the row; a healthy one says nothing. */
export function ListHealthBadge({
  list,
}: Readonly<{ list: Pick<List, "health"> }>) {
  const t = useT();
  if (list.health === "unavailable") {
    return <Badge job="status">{t("lists.health.unavailable")}</Badge>;
  }
  if (list.health === "ownerless") {
    return (
      <Badge job="status" tone="warning">
        {t("lists.health.ownerless")}
      </Badge>
    );
  }
  if (list.health === "invalid") {
    return (
      <Badge job="status" tone="danger">
        {t("lists.health.invalid")}
      </Badge>
    );
  }
  if (list.health === "retired_field") {
    return (
      <Badge job="status" tone="warning">
        {t("lists.health.retiredField")}
      </Badge>
    );
  }
  return null;
}

/** Which table a group draws. The list groups share one set of columns; with
 * lists off, a saved view's kind, count and audience go unsaid. */
export type LibraryTableGroup = LibraryGroup | "views";

/**
 * The library's rows: one saved view or list each. The name is a real link,
 * stretched over its row, so a row opens from the keyboard and in a new tab,
 * and a press on ⋯ or inside a dialog it opened never reaches a row handler.
 * Narrow, each row folds its facts onto a line under the name. A deleted row
 * hands focus to `returnFocusTo`, which outlives it.
 */
export function LibraryTable({
  label,
  items,
  group,
  captionOf,
  returnFocusTo,
}: Readonly<{
  label: string;
  items: readonly LibraryItem[];
  group: LibraryTableGroup;
  captionOf: (item: LibraryItem) => string;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const reader = useMe().data;
  const leadsOpening = reader && leadsOpeningFilters(reader);
  const facts: DataTableColumn<LibraryItem>[] = [
    {
      key: "kind",
      header: t("lists.col.kind"),
      render: (item) => (
        <span className="library-kind-cell">
          <LibraryKind item={item} />
        </span>
      ),
    },
    {
      key: "records",
      header: t("lists.col.recordType"),
      align: "end",
      render: (item) => <LibraryRecords item={item} />,
    },
    {
      key: "who",
      header: t("lists.sharingLabel"),
      render: (item) => <LibraryAudience item={item} />,
    },
  ];
  const columns: DataTableColumn<LibraryItem>[] = [
    {
      key: "name",
      header: t("lists.col.name"),
      grow: true,
      render: (item) => (
        <LibraryName
          item={item}
          href={hrefOf(item, leadsOpening)}
          caption={captionOf(item)}
        />
      ),
    },
    ...(group === "views" ? [] : facts),
    {
      key: "more",
      header: t("table.actions"),
      headerHidden: true,
      fold: "trail",
      render: (item) => (
        <LibraryRowMenu item={item} returnFocusTo={returnFocusTo} />
      ),
    },
  ];
  return (
    <DataTable
      label={label}
      rows={[...items]}
      rowKey={keyOf}
      columns={columns}
      bleed
      fold
    />
  );
}

function LibraryName({
  item,
  href,
  caption,
}: Readonly<{
  item: LibraryItem;
  href: string | undefined;
  caption: string;
}>) {
  const t = useT();
  const wordsOf = useTabWords();
  const name = nameOf(item);
  const {
    ref: nameRef,
    trigger: nameTrigger,
    tip: nameTip,
  } = useTruncationTooltipAround<HTMLSpanElement>(name);
  const {
    ref: captionRef,
    trigger: captionTrigger,
    tip: captionTip,
  } = useTruncationTooltip<HTMLSpanElement>(caption);
  return (
    <span className="library-name-cell">
      <TypeGlyph type={typeOf(item)} />
      {/* A builder view's caption is its filter, so its record type is said here. */}
      {item.kind === "view" && (
        <span className="sr-only">{wordsOf(item.tab).tab}</span>
      )}
      <span className="library-name-line">
        <span className="library-name-clip" ref={nameRef} {...nameTrigger}>
          {href ? (
            <AppLink className="library-name" data-icons-still href={href}>
              {name}
            </AppLink>
          ) : (
            <span className="library-name">{name}</span>
          )}
          {nameTip}
        </span>
        {item.kind === "list" && <ListHealthBadge list={item.list} />}
        {isArchived(item) && <Badge job="status">{t("record.archived")}</Badge>}
      </span>
      {caption && (
        <span
          className="t-caption library-caption"
          ref={captionRef}
          {...captionTrigger}
        >
          {caption}
          {captionTip}
        </span>
      )}
    </span>
  );
}

function LibraryKind({ item }: Readonly<{ item: LibraryItem }>) {
  const t = useT();
  return item.kind === "list" ? (
    <ListKindBadge list={item.list} quiet />
  ) : (
    <Badge job="category" wrap>
      {t("filters.library.kindView")}
    </Badge>
  );
}

const AUDIENCE_MARK: Record<List["sharing"], Visibility> = {
  private: "private",
  team: "team",
  workspace: "workspace",
};

/** Who finds a row: a saved view is the reader's alone; a list says its audience. */
function LibraryAudience({ item }: Readonly<{ item: LibraryItem }>) {
  const t = useT();
  const audienceOf = useListAudience();
  if (item.kind !== "list") {
    return (
      <VisibilityBadge state="private" label={t("lists.sharing.private")} />
    );
  }
  const audience = audienceOf(item.list);
  return (
    <VisibilityBadge
      state={valueFor(AUDIENCE_MARK, audience.reach, "selected")}
      label={audience.label}
    />
  );
}

/**
 * How many records a list holds that this reader can see, in its noun. A list
 * the server could not count says only its type: never a dash and never a zero.
 */
export function ListRecordsCount({
  list,
}: Readonly<{ list: Pick<List, "entity_type" | "visible_count"> }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const type = list.entity_type;
  const count = list.visible_count;
  if (count == null) {
    return <span>{t(labelFor(RECORD_TYPE_LABEL, type))}</span>;
  }
  const records = plural(RECORDS_COUNT_LABEL[type], count, {
    count: formatNumber(count, locale),
  });
  return (
    <>
      <span aria-hidden="true">{records}</span>
      <span className="sr-only">
        {t("filters.library.recordsSeen", { records })}
      </span>
    </>
  );
}

/** A saved view counts nothing until it is opened. A Live List's pulse counts
 * past changes, so it shows even when the members could not be counted. */
function LibraryRecords({ item }: Readonly<{ item: LibraryItem }>) {
  if (item.kind !== "list") {
    return null;
  }
  return (
    <span className="library-records t-num">
      <span>
        <ListRecordsCount list={item.list} />
      </span>
      {item.list.list_type === "dynamic" && <ListPulseBadge list={item.list} />}
    </span>
  );
}

/**
 * A row's own verbs: a saved view is renamed or deleted here; a Live List's
 * filter is edited by whoever may change it. A Shortlist has none.
 */
function LibraryRowMenu({
  item,
  returnFocusTo,
}: Readonly<{
  item: LibraryItem;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const label = t("filters.library.rowMore", { name: nameOf(item) });
  if (item.kind !== "list") {
    return (
      <span className="library-more">
        <OverflowMenu label={label} glyphs="action">
          <RenameViewAction
            view={item.view}
            resource={item.kind === "view" ? viewOf(item.tab) : item.type}
          />
          <DeleteViewAction view={item.view} returnFocusTo={returnFocusTo} />
        </OverflowMenu>
      </span>
    );
  }
  if (!mayEditFilter(item.list)) {
    return null;
  }
  return (
    <span className="library-more">
      <EditFilterAction list={item.list} square />
    </span>
  );
}

/**
 * What a Live List gained and lost since the reader last opened it, counting
 * only records they can see. Nothing on a first visit or a quiet list.
 */
export function ListPulseBadge({
  list,
}: Readonly<{ list: Pick<List, "since_last_visit"> }>) {
  const t = useT();
  const pulse = list.since_last_visit;
  if (!pulse || pulse.entered + pulse.left === 0) {
    return null;
  }
  const counts = { entered: String(pulse.entered), left: String(pulse.left) };
  return (
    <Badge job="count">
      <span aria-hidden="true">{t("lists.pulse.chip", counts)}</span>
      <span className="sr-only">{t("lists.pulse.label", counts)}</span>
    </Badge>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The library's rows and the words a list is described by: its kind, its
// health, what it gained since the last visit, and how many records it holds
// that this reader can see. Every saved view and list shares one table, so a
// view and a list read alike wherever they sit.

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import {
  Badge,
  Button,
  Field,
  OverflowMenu,
  Textarea,
  TextInput,
} from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { useFieldFaults } from "../../design-system/savepage";
import { Select } from "../../design-system/select";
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
import { RECORDS_COUNT_LABEL, viewOf } from "../../lib/filtersaddress";
import { leadsOpeningFilters } from "../../lib/leads.address";
import { fromHere } from "../../lib/navigatefrom";
import { blankRequired, refusalSentences } from "../../lib/problem";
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
import "./library.css";
import { labelFor, valueFor } from "../../lib/labelfor";
import {
  type List,
  type ListRecordType,
  useCreateList,
} from "../../lib/lists.queries";
import { TypeGlyph } from "./librarykinds";
import {
  type ListAudience,
  ListAudienceFields,
  useDefaultAudience,
  useListAudienceLabel,
} from "./listsharing";
import { DeleteViewAction, RenameViewAction } from "./viewactions";

/** The record types a list is made for on this screen, and their words. */
export const LIST_RECORD_TYPES = [
  "contact",
  "company",
  "deal",
  "lead",
] as const satisfies readonly ListRecordType[];

const RECORD_TYPE_LABEL: Record<ListRecordType, MessageKey> = {
  contact: "lists.type.contact",
  company: "lists.type.company",
  deal: "lists.type.deal",
  lead: "lists.type.lead",
  project: "lists.type.project",
};

/**
 * What a list is, in the reader's words rather than the wire's. A Live List
 * keeps itself current, so it wears info's tint; `quiet` drops its breathing
 * dot in a row, where nothing else moves.
 */
export function ListKindBadge({
  list,
  quiet = false,
}: Readonly<{ list: Pick<List, "list_type">; quiet?: boolean }>) {
  const t = useT();
  if (list.list_type !== "dynamic") {
    return quiet ? (
      <Badge job="category">{t("lists.kind.shortlist")}</Badge>
    ) : (
      <Badge>{t("lists.kind.shortlist")}</Badge>
    );
  }
  return quiet ? (
    <Badge job="category" tone="info">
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
      render: (item) => <LibraryKind item={item} />,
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
  const name = nameOf(item);
  const nameTip = useTruncationTooltipAround<HTMLSpanElement>(name);
  const captionTip = useTruncationTooltip<HTMLSpanElement>(caption);
  return (
    <span className="library-name-cell">
      <TypeGlyph type={typeOf(item)} />
      <span className="library-name-line">
        <span
          className="library-name-clip"
          ref={nameTip.ref}
          {...nameTip.trigger}
        >
          {href ? (
            <AppLink className="library-name" href={href}>
              {name}
            </AppLink>
          ) : (
            <span className="library-name">{name}</span>
          )}
          {nameTip.tip}
        </span>
        {item.kind === "list" && <ListHealthBadge list={item.list} />}
        {isArchived(item) && <Badge job="status">{t("record.archived")}</Badge>}
      </span>
      {caption && (
        <span
          className="t-caption library-caption"
          ref={captionTip.ref}
          {...captionTip.trigger}
        >
          {caption}
          {captionTip.tip}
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
    <Badge job="category">{t("filters.library.kindView")}</Badge>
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
  const audienceOf = useListAudienceLabel();
  if (item.kind !== "list") {
    return (
      <VisibilityBadge state="private" label={t("lists.sharing.private")} />
    );
  }
  return (
    <VisibilityBadge
      state={valueFor(AUDIENCE_MARK, item.list.sharing, "selected")}
      label={audienceOf(item.list)}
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
      {item.list.list_type === "dynamic" && <ListPulseBadge list={item.list} />}
      <ListRecordsCount list={item.list} />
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
        <OverflowMenu label={label}>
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
      <OverflowMenu label={label}>
        <EditFilterAction list={item.list} />
      </OverflowMenu>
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

/**
 * "New Shortlist": an empty list of chosen records, named and typed here and
 * filled from a selection or a record page. A Live List is made from the
 * builder instead, where its filter is previewed before it is saved.
 */
export function NewShortlistAction() {
  const t = useT();
  const { locale } = useLocale();
  const defaultAudience = useDefaultAudience();
  const create = useCreateList();
  const [open, setOpen] = useState(false);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const nameLabel = t("lists.name");
  const purposeLabel = t("lists.purpose");
  const labels = { name: nameLabel, purpose: purposeLabel };
  const [name, setName] = useState("");
  const [purpose, setPurpose] = useState("");
  const [entityType, setEntityType] = useState<ListRecordType>("contact");
  const [audience, setAudience] = useState<ListAudience>(defaultAudience);
  return (
    <>
      <Button
        onClick={() => {
          // Every opening starts from nothing typed before: a kept draft under
          // a reset audience would be shared wider than the reader chose.
          setName("");
          setPurpose("");
          setEntityType("contact");
          setAudience(defaultAudience);
          create.reset();
          faults.show(new Map());
          setOpen(true);
        }}
      >
        {t("lists.newShortlist")}
      </Button>
      <ConfirmModal
        open={open}
        onClose={() => setOpen(false)}
        intent="form"
        title={t("lists.newShortlistTitle")}
        confirmLabel={t("lists.create")}
        bodyRef={faultsRoot}
        pending={create.isPending}
        error={refusalSentences(create.error, t, labels).rest}
        onConfirm={() => {
          if (faults.show(blankRequired(locale, { name: [nameLabel, name] }))) {
            return;
          }
          const from = fromHere();
          create.mutate(
            {
              name: name.trim(),
              purpose: purpose.trim(),
              entityType,
              listType: "static",
              sharing: audience.sharing,
              teamId: audience.sharing === "team" ? audience.teamId : null,
            },
            {
              onSuccess: (list) => {
                setOpen(false);
                from.navigate({ screen: "lists", id: list.id });
              },
              onError: (error) =>
                faults.show(refusalSentences(error, t, labels).byField),
            },
          );
        }}
      >
        <Field label={nameLabel} required error={faults.of("name")}>
          {(control) => (
            <TextInput
              {...control}
              value={name}
              onChange={(event) => {
                setName(event.target.value);
                faults.edited("name");
              }}
            />
          )}
        </Field>
        <Field label={t("lists.recordTypeLabel")}>
          {(control) => (
            <Select
              {...control}
              value={entityType}
              onChange={(next) => setEntityType(next as ListRecordType)}
              options={LIST_RECORD_TYPES.map((type) => ({
                value: type,
                label: t(labelFor(RECORD_TYPE_LABEL, type)),
              }))}
            />
          )}
        </Field>
        <Field label={purposeLabel} error={faults.of("purpose")}>
          {(control) => (
            <Textarea
              {...control}
              value={purpose}
              onChange={(event) => {
                setPurpose(event.target.value);
                faults.edited("purpose");
              }}
            />
          )}
        </Field>
        <ListAudienceFields
          value={audience}
          onChange={setAudience}
          ownerIsReader
        />
      </ConfirmModal>
    </>
  );
}

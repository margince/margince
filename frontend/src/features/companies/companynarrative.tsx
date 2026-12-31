// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { mapCompanyUpdate } from "../../components/companyform";
import { useUnsavedGuard } from "../../components/unsaved";
import { Button } from "../../design-system/atoms";
import { EditableValue } from "../../design-system/editablevalue";
import { FieldEditDialog } from "../../design-system/fieldeditdialog";
import { Heading } from "../../design-system/heading";
import { Package, Plus, Target } from "../../design-system/icons";
import { InlineTextControl } from "../../design-system/inlinetext";
import { useLineClamped } from "../../design-system/lineclamp";
import { listFormat } from "../../format/formatters";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";
import { IconTile } from "./companyprofilefigures";
import type {
  NarrativeField,
  NarrativeKey,
  NarrativeSide,
} from "./companyprofiletab";
import { SidecarFieldDialog, SidecarMarks } from "./companyraildetails";
import { useCompanyFieldSave } from "./companyrailedit";
import "./companyprofilechapter.css";

type Company = components["schemas"]["Company"];

const SIDES: readonly Readonly<{
  side: NarrativeSide;
  title: MessageKey;
  icon: ReactNode;
}>[] = [
  { side: "sells", title: "co.profile.sells", icon: <Package /> },
  { side: "buys", title: "co.profile.buys", icon: <Target /> },
];

/** The filled fields as two columns of label over text. */
export function NarrativeColumns({
  companyId,
  fields,
  canEdit,
  onEdit,
}: Readonly<{
  companyId: string;
  fields: readonly NarrativeField[];
  canEdit: boolean;
  onEdit: (field: NarrativeField) => void;
}>) {
  const t = useT();
  const sides = SIDES.map((one) => ({
    ...one,
    fields: fields.filter((field) => field.side === one.side),
  })).filter((one) => one.fields.length > 0);
  if (sides.length === 0) {
    return null;
  }
  return (
    <div className="co-narrative">
      {sides.map((one) => (
        <div key={one.side} className="co-narrative-side">
          <div className="co-narrative-head">
            <IconTile icon={one.icon} />
            <Heading size="xsmall" as="h3">
              {t(one.title)}
            </Heading>
          </div>
          <dl className="co-narrative-fields">
            {one.fields.map((field) => (
              <div
                key={field.key}
                className="co-narrative-field"
                id={anchorOf(field.key)}
              >
                <dt className="co-narrative-label">
                  <span className="t-label">{field.label}</span>
                  {field.key !== "description" && (
                    <SidecarMarks
                      companyId={companyId}
                      field={field.key}
                      current={field.row}
                      canAsk={canEdit}
                    />
                  )}
                </dt>
                <dd className="co-narrative-value">
                  <NarrativeText
                    field={field}
                    onEdit={canEdit ? () => onEdit(field) : undefined}
                  />
                </dd>
              </div>
            ))}
          </dl>
        </div>
      ))}
    </div>
  );
}

// Not `ClampedText`: it draws its toggle with the text, and here the text is
// inside the edit press, where no second button may be.
function NarrativeText({
  field,
  onEdit,
}: Readonly<{ field: NarrativeField; onEdit?: () => void }>) {
  const t = useT();
  const textId = useId();
  const [open, setOpen] = useState(false);
  const [box, clipped] = useLineClamped(open, field.value);
  const toggle = t(open ? "timeline.textLess" : "timeline.textMore");
  const text = (
    <span
      ref={box}
      id={textId}
      className="co-narrative-text"
      data-clamped={open ? undefined : ""}
    >
      {field.value}
    </span>
  );
  return (
    <>
      {onEdit ? (
        <EditableValue
          editLabel={t("inlineChoice.change", { field: field.label })}
          onEdit={onEdit}
        >
          {text}
        </EditableValue>
      ) : (
        text
      )}
      {(clipped || open) && (
        <Button
          variant="link"
          aria-label={`${toggle}, ${field.label}`}
          aria-expanded={open}
          aria-controls={textId}
          onClick={() => setOpen(!open)}
        >
          {toggle}
        </Button>
      )}
    </>
  );
}

/** The fields nobody filled, as one line of add verbs, or of names for a reader. */
export function NarrativeMissing({
  fields,
  lead,
  canEdit,
  onEdit,
}: Readonly<{
  fields: readonly NarrativeField[];
  lead: MessageKey;
  canEdit: boolean;
  onEdit: (field: NarrativeField) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (fields.length === 0) {
    return null;
  }
  return (
    <div className="co-narrative-missing">
      <span className="t-caption">{t(lead)}</span>
      {canEdit ? (
        fields.map((field) => (
          <Button
            key={field.key}
            id={anchorOf(field.key)}
            variant="link"
            aria-haspopup="dialog"
            aria-label={t("co.profile.addField", { field: field.label })}
            onClick={() => onEdit(field)}
          >
            <Plus aria-hidden="true" />
            {field.label}
          </Button>
        ))
      ) : (
        <span>
          {listFormat(locale, { style: "short", type: "unit" }).format(
            fields.map((field) => field.label),
          )}
        </span>
      )}
    </div>
  );
}

type Opened = Readonly<{
  // The field and the company as they were when the editor opened.
  field: NarrativeField;
  company: Company;
  open: boolean;
  saved: boolean;
}>;

/**
 * The editor both the columns and the missing line open. It lives above the
 * two, because a first save moves the field from one to the other.
 */
export function useNarrativeEditor(company: Company, canEdit: boolean) {
  const [opened, setOpened] = useState<Opened | null>(null);
  const returned = useRef<Opened | null>(null);
  const settle = (change: Partial<Opened>) =>
    setOpened((now) => now && { ...now, ...change });
  const open = opened?.open === true && canEdit;
  // After the dialog's own hand-back, which finds no opener once the field moved.
  useEffect(() => {
    if (open || !opened?.saved || returned.current === opened) {
      return;
    }
    returned.current = opened;
    editControlOf(opened.field.key)?.focus();
  }, [open, opened]);
  return {
    edit: (field: NarrativeField) =>
      setOpened({ field, company, open: true, saved: false }),
    element: opened && (
      <NarrativeDialog
        key={opened.field.key}
        field={opened.field}
        company={opened.company}
        label={opened.field.label}
        open={open}
        onClose={() => settle({ open: false })}
        onSaved={() => settle({ saved: true })}
      />
    ),
  };
}

type DialogProps = Readonly<{
  company: Company;
  label: string;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}>;

function NarrativeDialog({
  field,
  ...props
}: DialogProps & Readonly<{ field: NarrativeField }>) {
  if (field.key === "description") {
    return <DescriptionDialog {...props} />;
  }
  const { company, ...dialog } = props;
  return (
    <SidecarFieldDialog
      companyId={company.id}
      anchor={company.is_anchor === true}
      field={field.key}
      row={field.row}
      multiline
      {...dialog}
    />
  );
}

function DescriptionDialog({
  company,
  label,
  open,
  onClose,
  onSaved,
}: DialogProps) {
  const save = useCompanyFieldSave(company);
  const [dirty, setDirty] = useState(false);
  useUnsavedGuard(dirty);
  return (
    <FieldEditDialog
      open={open}
      label={label}
      value={company.description ?? ""}
      onClose={onClose}
      onSave={async (next) => {
        await save(mapCompanyUpdate({ description: next }, {}));
        onSaved();
      }}
      onDirtyChange={setDirty}
    >
      {(field) => (
        <InlineTextControl
          field={field}
          multiline
          maxLength={TEXT_LIMITS.document}
        />
      )}
    </FieldEditDialog>
  );
}

function anchorOf(key: NarrativeKey) {
  return `co-narrative-${key}`;
}

// The control that edits a field, wherever the last save left it.
function editControlOf(key: NarrativeKey): HTMLElement | null {
  const spot = document.getElementById(anchorOf(key));
  return spot instanceof HTMLButtonElement
    ? spot
    : (spot?.querySelector<HTMLElement>("button[aria-haspopup='dialog']") ??
        null);
}

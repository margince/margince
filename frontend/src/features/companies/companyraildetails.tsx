// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useCallback, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useUnsavedGuard } from "../../components/unsaved";
import { EvidenceMark } from "../../design-system/evidencemark";
import {
  FieldEditDialog,
  useFieldEditor,
} from "../../design-system/fieldeditdialog";
import { FieldRow } from "../../design-system/fieldgrid";
import { InlineText, InlineTextControl } from "../../design-system/inlinetext";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { unwrap } from "../../lib/problem";
import { invalidateCompany } from "../../lib/recordwritekeys";
import { VatMark } from "./companyvatmark";
import { useDerivedSource } from "./evidencesource";
import { profileFieldsKey } from "./evidenceverdict";

type ProfileField = components["schemas"]["CompanyProfileField"];
// The path parameter's own closed vocabulary, taken from the generated contract
// rather than respelled: a field name this endpoint does not accept is then a
// compile error here rather than a 422 the reader meets.
type ProfileFieldKey = components["parameters"]["ProfileFieldKey"];

// A value that has no column on `company` and is written through the
// profile-field path (`useSidecarSave`).
export function SidecarFieldRow(props: SidecarFieldProps) {
  const t = useT();
  const label =
    props.label ?? (props.labelKey ? t(props.labelKey) : props.field);
  return (
    <FieldRow label={label} icon={props.icon}>
      <SidecarFieldValue {...props} />
    </FieldRow>
  );
}

type SidecarFieldProps = Readonly<{
  companyId: string;
  // The record's `is_anchor`: its fields are also the settings company profile.
  anchor: boolean;
  fields: readonly ProfileField[];
  // Whether `fields` is an ANSWER or merely the empty list a pending or failed
  // read stands in with. The two are not the same claim: an answered read
  // saying a field has no row means the write creates one, while an unanswered
  // read saying the same thing means nobody knows — and sending no If-Match on
  // that guess overwrites a value the reader never saw. Editing waits for the
  // answer.
  fieldsLoaded: boolean;
  field: ProfileFieldKey;
  // Pass one of the two: a literal key, or a name read from the field
  // vocabulary (`profileFieldLabel`).
  labelKey?: MessageKey;
  label?: string;
  // The kind-of-fact glyph, when the caller knows the kind.
  icon?: ReactNode;
  placeholderKey: MessageKey;
  // Why an empty field is empty, shown to a reader who cannot fill it.
  emptyKey?: MessageKey;
  canEdit: boolean;
  readOnlyReason: string | undefined;
  multiline?: boolean;
  guardDetails?: boolean;
}>;

/** One sidecar field's value and its marks, for a row its caller draws. */
export function SidecarFieldValue({
  labelKey,
  label: labelText,
  placeholderKey,
  emptyKey,
  canEdit,
  readOnlyReason,
  multiline,
  ...target
}: SidecarFieldProps) {
  const t = useT();
  const write = useSidecarWrite(target);
  const label = labelText ?? (labelKey ? t(labelKey) : target.field);
  return (
    <>
      {/* The value is the control that opens its edit, so the receipt is a
          second control beside it, as the VAT verdict is. */}
      <InlineText
        label={label}
        value={write.current?.value ?? ""}
        placeholder={t(placeholderKey)}
        emptyText={emptyKey ? t(emptyKey) : undefined}
        multiline={multiline}
        canEdit={canEdit && target.fieldsLoaded}
        readOnlyReason={readOnlyReason}
        onEditingChange={write.onEditingChange}
        onDirtyChange={write.setDirty}
        onSave={write.save}
      />
      <SidecarMarks
        companyId={target.companyId}
        field={target.field}
        current={write.current}
        canAsk={canEdit}
      />
    </>
  );
}

type SidecarTarget = Pick<
  SidecarFieldProps,
  "companyId" | "anchor" | "fields" | "fieldsLoaded" | "field" | "guardDetails"
>;

const asLine = (draft: string) => draft.trim();

/**
 * One sidecar field changed as a flow of its own: its stored row, the dialog
 * that changes it, and `open` when this reader may. `multiline` edits a
 * paragraph, as `SidecarFieldValue` does.
 */
export function useSidecarFieldFlow(
  target: SidecarTarget &
    Readonly<{ label: string; canEdit: boolean; multiline?: boolean }>,
) {
  const write = useSidecarWrite(target);
  const canEdit = target.canEdit && target.fieldsLoaded;
  const { open, editing } = useFieldEditor(canEdit, write.onEditingChange);
  return {
    current: write.current,
    open: canEdit ? () => editing(true) : undefined,
    element: (
      <FieldEditDialog
        open={open}
        label={target.label}
        value={write.current?.value ?? ""}
        settle={target.multiline ? undefined : asLine}
        onClose={() => editing(false)}
        onSave={write.save}
        onDirtyChange={write.setDirty}
      >
        {(field) => (
          <InlineTextControl field={field} multiline={target.multiline} />
        )}
      </FieldEditDialog>
    ),
  };
}

function useSidecarWrite({
  companyId,
  anchor,
  fields,
  field,
  guardDetails,
}: SidecarTarget) {
  const store = useSidecarSave();
  const [dirty, setDirty] = useState(false);
  useUnsavedGuard(dirty, guardDetails ? "details" : undefined);
  const current = fields.find((one) => one.field === field);
  // The row the editor opened on: a refetch while it is open must not move the
  // precondition, or the save overwrites a concurrent change.
  const [opened, setOpened] = useState(current);
  const onEditingChange = useCallback(
    (editing: boolean) => {
      if (editing) setOpened(current);
    },
    [current],
  );
  const save = (next: string) =>
    store({ companyId, anchor, field, row: opened, value: next });
  return { current, onEditingChange, setDirty, save };
}

type SidecarWrite = Readonly<{
  companyId: string;
  anchor: boolean;
  field: ProfileFieldKey;
  // The stored row the editor opened on, absent for a field nobody has stated.
  row: ProfileField | undefined;
  value: string;
}>;

function useSidecarSave() {
  const queryClient = useQueryClient();
  return async ({ companyId, anchor, field, row, value }: SidecarWrite) => {
    unwrap(
      await api.PATCH("/companies/{id}/profile-fields/{field}", {
        params: {
          path: { id: companyId, field },
          // A field with no row has no version to pin: the write creates it.
          ...(row ? ifMatch(requireVersion(row.version)) : {}),
        },
        body: { value: value.trim() },
      }),
    );
    // The record read and the 360 both describe this field too.
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: profileFieldsKey(companyId) }),
      invalidateCompany(queryClient, { id: companyId, is_anchor: anchor }),
    ]);
  };
}

/**
 * The paragraph dialog of one sidecar field, for a caller that opens it from
 * more than one place. `row` is the stored row the caller opened it on.
 */
export function SidecarFieldDialog({
  row,
  label,
  open,
  onClose,
  onSaved,
  ...target
}: Readonly<{
  companyId: string;
  anchor: boolean;
  field: ProfileFieldKey;
  row: ProfileField | undefined;
  label: string;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}>) {
  const store = useSidecarSave();
  const [dirty, setDirty] = useState(false);
  useUnsavedGuard(dirty);
  return (
    <FieldEditDialog
      open={open}
      label={label}
      value={row?.value ?? ""}
      onClose={onClose}
      onSave={async (next) => {
        await store({ ...target, row, value: next });
        onSaved();
      }}
      onDirtyChange={setDirty}
    >
      {(field) => <InlineTextControl field={field} multiline />}
    </FieldEditDialog>
  );
}

/** The receipt and, for a VAT number, the register's verdict beside a sidecar value. */
export function SidecarMarks({
  companyId,
  field,
  current,
  canAsk,
}: Readonly<{
  companyId: string;
  field: ProfileFieldKey;
  current: ProfileField | undefined;
  canAsk: boolean;
}>) {
  const t = useT();
  const sourceOf = useDerivedSource();
  // A value a machine read keeps its receipt. Absent for a value a human typed:
  // a mark with nothing behind it teaches the reader to stop opening them.
  const source = current ? sourceOf(current) : undefined;
  return (
    <>
      {source && current && (
        <EvidenceMark
          value={t("evidence.mark")}
          subject={current.value}
          source={source}
        />
      )}
      {/* The register's verdict beside the number it answers for. Only once a
          number exists: a mark on an empty field would say the register had
          declined to recognise something nobody has stated. */}
      {field === "register_vat" && current?.value && (
        <VatMark companyId={companyId} stated={current.value} canAsk={canAsk} />
      )}
    </>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useRef, useState } from "react";
import { Button, Field, Radio } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { ChevronDown, ChevronUp, Plus, Trash2 } from "../design-system/icons";
import { ordinalNumber } from "../format/format";
import { useT } from "../i18n";
import {
  type CreateField,
  type FormRow,
  fieldControl,
  fieldLabel,
  type SubField,
} from "./create";
import { withRefusals } from "./create.controls";
import { withPrimaryMarked, withRowMoved, withRowUpdated } from "./createrows";
import "./repeatablerowsfield.css";

// A repeatable-row field (emails/phones/domains): each existing row renders
// its subfields via the same fieldControl every scalar field uses, plus an
// optional "primary" radio (selecting one clears it on every other row),
// move-up/move-down and a remove button; an "Add" button appends a blank row.
// Rows live in the second `rows` channel — never merged into `values` — so
// scalar-only screens stay untouched.
export function RepeatableRowsField({
  field,
  formId,
  rows,
  setRows,
  labelHidden,
  error,
  refusedRow,
  refusalId: outerRefusalId,
  below,
}: Readonly<{
  field: CreateField;
  formId: string;
  rows: FormRow[];
  setRows: (next: FormRow[]) => void;
  /** Where the surface around the group already names it: a dialog titled for it. */
  labelHidden?: boolean;
  /** What the server refused in these rows, said under them. */
  error?: string;
  /** The one row `error` names, by its place in the list; null names none, absent names all. */
  refusedRow?: number | null;
  /** A refusal said outside the rows, such as their section's. */
  refusalId?: string;
  /** Drawn under the refusal, inside the group, so it reads with the rows it is about. */
  below?: ReactNode;
}>) {
  const t = useT();
  const [valueField, ...detailFields] = field.rowFields ?? [];
  const primaryKey = field.primaryKey;
  const typeKey = field.typeKey;
  const typeDefault = field.typeDefault ?? "";
  // Reorder moves nothing on screen a sighted reader cannot see, but a screen
  // reader hears only the button it pressed — so the new position is announced
  // through a polite live region rather than left silent.
  const [moveNotice, setMoveNotice] = useState("");

  // Every press that changes the row list decides where focus goes next, or
  // it falls to <body>: a reorder must follow the row that MOVED rather than
  // the fixed DOM position the index key reuses (otherwise the next press acts
  // on whatever row slid into that slot), removing the last row unmounts the
  // very button that was pressed, and Add would strand focus behind the row it
  // created. Each handler leaves a finder for the element that should hold
  // focus once the re-render has produced it.
  const containerRef = useRef<HTMLDivElement>(null);
  const pendingFocus = useRef<
    ((container: HTMLElement) => HTMLElement | null) | null
  >(null);
  useEffect(() => {
    const findTarget = pendingFocus.current;
    if (!findTarget || !containerRef.current) {
      return;
    }
    pendingFocus.current = null;
    findTarget(containerRef.current)?.focus();
  });

  function updateRow(index: number, key: string, value: string) {
    setRows(withRowUpdated(rows, index, key, value));
  }

  function markPrimary(index: number) {
    if (!primaryKey) {
      return;
    }
    setRows(withPrimaryMarked(rows, index, primaryKey));
  }

  function moveRow(index: number, direction: "up" | "down") {
    const target = direction === "up" ? index - 1 : index + 1;
    if (target < 0 || target >= rows.length) {
      return;
    }
    // When the moved row reaches an end its own direction button disables, so
    // focus lands on the opposite one rather than falling to <body>.
    const dirEnabledAtTarget =
      direction === "up" ? target > 0 : target < rows.length - 1;
    const dir = dirEnabledAtTarget
      ? direction
      : direction === "up"
        ? "down"
        : "up";
    pendingFocus.current = (container) =>
      container.querySelector(`[data-move="${dir}"][data-row="${target}"]`);
    setRows(withRowMoved(rows, index, direction));
    setMoveNotice(t("field.rowMoved", { n: ordinalNumber(target + 1) }));
  }

  function removeRow(index: number) {
    // The remove control now at this position — the row that slid in, or the
    // new last row when the removed one was last — or Add once no row is left.
    const survivor = Math.min(index, rows.length - 2);
    pendingFocus.current = (container) =>
      container.querySelector(
        survivor < 0 ? "[data-add-row]" : `[data-remove="${survivor}"]`,
      );
    setRows(rows.filter((_, rowIndex) => rowIndex !== index));
  }

  function addRow() {
    // Focus follows the row the press created rather than staying on Add, so
    // a keyboard user types into the new row without tabbing backwards.
    const created = rows.length;
    pendingFocus.current = (container) =>
      container
        .querySelectorAll(".repeatablerowsfield-row")
        .item(created)
        ?.querySelector("input, textarea, select, button") ?? null;
    setRows([...rows, typeKey ? { [typeKey]: typeDefault } : {}]);
  }

  // The refusal names the rows' values, so each value box it names points at it.
  const refusalId = `${formId}-${field.key}-refusal`;
  const refusalsOf = (index: number) => [
    error && (refusedRow === undefined || refusedRow === index)
      ? refusalId
      : undefined,
    outerRefusalId,
  ];
  // Rows to order or choose between only once there are two.
  const several = rows.length > 1;

  function subFieldControl(subField: SubField, index: number) {
    const row = rows[index] ?? {};
    const Icon = subField.icon;
    return (
      <Field
        key={subField.key}
        className={
          subField === valueField
            ? "repeatablerowsfield-value"
            : "repeatablerowsfield-detail"
        }
        label={t(subField.label)}
        // One row's value is named by the group's label above it.
        labelHidden={subField === valueField && !several && !labelHidden}
        required={subField.required}
        icon={Icon && <Icon />}
      >
        {(control) =>
          fieldControl(
            subField,
            subField === valueField
              ? withRefusals(control, refusalsOf(index))
              : control,
            row[subField.key] ?? "",
            (next) => updateRow(index, subField.key, next),
            t,
          )
        }
      </Field>
    );
  }

  return (
    <div
      className="field-repeatable repeatablerowsfield-group"
      ref={containerRef}
    >
      {!labelHidden && (
        <span className="t-label">
          {fieldLabel(field, t)}
          {field.required ? " *" : ""}
        </span>
      )}
      {rows.length > 0 && (
        <div className="repeatablerowsfield-rows">
          {rows.map((row, index) => (
            // Rows have no stable identity until saved, so index is the only key.
            // biome-ignore lint/suspicious/noArrayIndexKey: every cell is controlled from rows[index], so a swap re-renders in place
            <div key={index} className="repeatablerowsfield-row">
              {valueField && subFieldControl(valueField, index)}
              <div className="repeatablerowsfield-details">
                {detailFields.map((subField) =>
                  subFieldControl(subField, index),
                )}
                {primaryKey && several && (
                  <Radio
                    className="t-label repeatablerowsfield-primary"
                    name={`${formId}-${field.key}-primary`}
                    checked={row[primaryKey] === "true"}
                    onChange={() => markPrimary(index)}
                    label={t("field.primary")}
                  />
                )}
                <div className="repeatablerowsfield-actions">
                  {several && (
                    <>
                      <Button
                        type="button"
                        variant="bare"
                        iconOnly
                        data-move="up"
                        data-row={index}
                        disabled={index === 0}
                        aria-label={t("field.moveRowUp", {
                          n: ordinalNumber(index + 1),
                        })}
                        onClick={() => moveRow(index, "up")}
                      >
                        <ChevronUp aria-hidden />
                      </Button>
                      <Button
                        type="button"
                        variant="bare"
                        iconOnly
                        data-move="down"
                        data-row={index}
                        disabled={index === rows.length - 1}
                        aria-label={t("field.moveRowDown", {
                          n: ordinalNumber(index + 1),
                        })}
                        onClick={() => moveRow(index, "down")}
                      >
                        <ChevronDown aria-hidden />
                      </Button>
                    </>
                  )}
                  <Button
                    type="button"
                    variant="bare"
                    iconOnly
                    data-remove={index}
                    aria-label={t("field.removeRowLabel", {
                      n: ordinalNumber(index + 1),
                    })}
                    onClick={() => removeRow(index)}
                  >
                    <Trash2 aria-hidden />
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
      {error && <ErrorLine id={refusalId}>{error}</ErrorLine>}
      {below}
      <Button
        type="button"
        className="repeatablerowsfield-add"
        data-add-row
        onClick={addRow}
      >
        <Plus aria-hidden />
        {field.addLabel ? t(field.addLabel) : fieldLabel(field, t)}
      </Button>
      <p className="sr-only" role="status" aria-live="polite">
        {moveNotice}
      </p>
    </div>
  );
}

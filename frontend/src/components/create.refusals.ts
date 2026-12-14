import type { MessageKey } from "../i18n/en";
import { writeFailureKey } from "../lib/connectivity";
import {
  type FieldLabel,
  ProblemError,
  problemCodeOf,
  problemFieldErrorsOf,
  problemStatus,
  refusalSentences,
} from "../lib/problem";
import { problemRequestId } from "../lib/problembody";
import { PROBLEM_CODE_COPY } from "../lib/problemcodecopy";
import { type CreateField, fieldLabel } from "./create.fields";

export type FieldRefusals = Readonly<{
  // The sentence for each form field the server refused, keyed by field key.
  byField: ReadonlyMap<string, string>;
  // Every refusal found a field to stand beside, so the foot of the form has
  // nothing left to say.
  allPlaced: boolean;
  // What the foot says: null once every refusal stands beside a field.
  rest: string | null;
  // The field a conflict landed on, by field key.
  conflictAt?: string;
}>;

type WireConflict = NonNullable<
  NonNullable<Parameters<typeof refusalSentences>[3]>["conflict"]
>;

// A unique field, by field key, and what a 409 that names it says there:
// refusalSentences' own conflict, with a sentence that may read the refusal.
export type CreateConflict = Omit<WireConflict, "sentence"> &
  Readonly<{ sentence: string | ((error: unknown) => string) }>;

// Every key a field's values reach the server under. A row list's rows send
// theirs under each row field's own key.
export function wireKeys(field: CreateField): string[] {
  return [
    field.wireField ?? field.key,
    field.offers?.pickedKey,
    ...(field.rowFields ?? []).map((row) => row.key),
  ].filter((key): key is string => key !== undefined);
}

// A 422 names the wire field. A form field whose key differs (an amount typed
// in major units, sent as amount_minor) declares it as wireField. An offered
// box sends its pick under `pickedKey`. A refused row of a row list is named by
// its place in the list, and stands beside that list.
export function fieldRefusals(
  error: unknown,
  fields: readonly CreateField[],
  t: (key: MessageKey) => string,
  conflict?: CreateConflict | readonly CreateConflict[],
  // The values the refused submit carried, for a limit that reads them.
  sent: Readonly<Record<string, string>> = {},
): FieldRefusals {
  const { labels, fieldKeys } = wireLabels(error, fields, t, sent);
  const placed = placedConflict(error, t, conflict);
  const refused = refusalSentences(
    error,
    t,
    labels,
    placed && { conflict: onWire(placed, fields) },
  );
  const byField = new Map<string, string>();
  for (const [wire, sentence] of refused.byField) {
    byField.set(fieldKeys.get(wire) ?? wire, sentence);
  }
  return {
    byField,
    allPlaced: byField.size > 0 && refused.rest === null,
    rest: refused.rest,
    conflictAt: placed?.field,
  };
}

// Each wire name the refusal may use, with its field's label and key.
function wireLabels(
  error: unknown,
  fields: readonly CreateField[],
  t: (key: MessageKey) => string,
  sent: Readonly<Record<string, string>>,
) {
  const labels: Record<string, FieldLabel> = {};
  const fieldKeys = new Map<string, string>();
  for (const field of fields) {
    for (const wire of wireKeys(field)) {
      if (fieldKeys.has(wire)) continue;
      const label = fieldLabel(field, t);
      const { limit } = field;
      labels[wire] = limit
        ? { label, limit: (bound) => limit(bound, sent) }
        : label;
      fieldKeys.set(wire, field.key);
    }
  }
  for (const { field: wire } of problemFieldErrorsOf(error)) {
    const list = rowListOf(wire, fields);
    if (list === undefined || fieldKeys.has(wire)) continue;
    labels[wire] = fieldLabel(list, t);
    fieldKeys.set(wire, list.key);
  }
  return { labels, fieldKeys };
}

// The row list a refusal names by one of its rows, as `phones[1].phone`.
function rowListOf(
  wire: string,
  fields: readonly CreateField[],
): CreateField | undefined {
  const row = /^([^[\]]+)\[\d+\]\.([^.[\]]+)$/.exec(wire);
  if (!row) return undefined;
  const [, list, key] = row;
  return fields.find(
    (field) =>
      field.key === list && field.rowFields?.some((sub) => sub.key === key),
  );
}

// The conflict this refusal answers, its sentence read. Asked of
// refusalSentences itself, so which code a conflict answers stays its rule.
function placedConflict(
  error: unknown,
  t: (key: MessageKey) => string,
  conflict: CreateConflict | readonly CreateConflict[] | undefined,
): WireConflict | undefined {
  const conflicts: readonly CreateConflict[] =
    conflict === undefined ? [] : "field" in conflict ? [conflict] : conflict;
  const hit = conflicts.find((candidate) =>
    refusalSentences(
      error,
      t,
      {},
      {
        conflict: { ...candidate, sentence: "" },
      },
    ).byField.has(candidate.field),
  );
  if (hit === undefined) return undefined;
  const { sentence } = hit;
  const said = typeof sentence === "function" ? sentence(error) : sentence;
  return { ...hit, sentence: unreferenced(said, error, t) };
}

// A sentence beside a field is about the value; the request's reference
// belongs to the line at the foot.
function unreferenced(
  sentence: string,
  error: unknown,
  t: (key: MessageKey) => string,
): string {
  const id =
    error instanceof ProblemError ? problemRequestId(error.problem) : null;
  const suffix = id === null ? "" : ` ${t("common.errorReference")}: ${id}`;
  return suffix !== "" && sentence.endsWith(suffix)
    ? sentence.slice(0, -suffix.length)
    : sentence;
}

// A conflict names its field by key; the refusal names the wire field.
function onWire(
  conflict: WireConflict,
  fields: readonly CreateField[],
): WireConflict {
  const unique = fields.find((field) => field.key === conflict.field);
  return { ...conflict, field: unique?.wireField ?? conflict.field };
}

// What the form's foot says of a refusal no field stands beside.
export function footLine(
  error: unknown,
  refused: FieldRefusals,
  t: (key: MessageKey) => string,
): string | null {
  return refused.allPlaced ? null : (failureLine(error, t) ?? refused.rest);
}

// A failure the catalog has no sentence for: what was typed stays, so the line
// says so. The reference still names the request.
function failureLine(
  error: unknown,
  t: (key: MessageKey) => string,
): string | null {
  const unworded =
    error instanceof ProblemError
      ? problemStatus(error) >= 500 &&
        !PROBLEM_CODE_COPY.has(problemCodeOf(error) ?? "")
      : writeFailureKey(error) === null;
  if (!unworded) return null;
  const id =
    error instanceof ProblemError ? problemRequestId(error.problem) : null;
  const line = t("create.failedKept");
  return id === null ? line : `${line} ${t("common.errorReference")}: ${id}`;
}

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import type { ActionKey } from "../design-system/actionicons";
import { Button } from "../design-system/atoms";
import { IconAction } from "../design-system/iconaction";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { derivedRecordKeys } from "../lib/activitykeys";
import { catalogOfRecord } from "../lib/customfields.logic";
import { sameEditValue } from "../lib/independentedit";
import { ProblemError, problemExistingId } from "../lib/problem";
import type { Route } from "../lib/router";
import {
  type CreateField,
  type FormRows,
  RecordFormBody,
  usePublishedValues,
} from "./create";
import { useSettledOpen } from "./create.dialog";
import { type CreateConflict, fieldRefusals } from "./create.refusals";
import {
  prefillFromRecord,
  prefillRowsFromRecord,
  seedMissingFields,
} from "./edit.prefill";
import { useAnswerlessRows } from "./edit.rows";
import "../design-system/querystates.css";

// The agent rail's WROTE head for an edit, keyed by `recordKey` (agentrail-
// copy.ts). Only the four record kinds a salesperson edits by hand carry
// one; every other screen this hook also serves (products, offer templates,
// relationships, webhooks, pipeline stages...) gets none.
const EDIT_MUTATION_HEAD: Readonly<Partial<Record<string, string>>> = {
  company: "company-edit",
  contact: "contact-edit",
  deal: "deal-edit",
  lead: "lead-edit",
};

// The shared post-update choreography: run the screen-supplied PATCH, then
// refresh both the list and the specific record so the 360 reflects the new
// version. A 409 version_skew surfaces as mutation.error (rendered by the form),
// never a silent overwrite.
export function useUpdateRecord<Updated extends { id: string }>({
  update,
  invalidate,
  recordKey,
  recordId,
  savedMessage,
  onDone,
}: Readonly<{
  update: (
    values: Record<string, unknown>,
    rows?: FormRows,
    opened?: Record<string, unknown> & { id: string; version?: number },
  ) => Promise<Updated>;
  invalidate: string;
  recordKey: string;
  // The id of the record being edited, known up front unlike a create: used
  // only to name the agent rail's line, never the transport.
  recordId?: string;
  // What the reader is told once it has landed, already translated. REQUIRED:
  // the dialog closing is the caller dismissing its own form, not the server
  // agreeing to anything, and an edit that changes a field the reader cannot
  // see behind the dialog left them with no evidence either way.
  //
  // A FUNCTION wherever the sentence names the record, because the edit may be
  // what changed that name: built from the row the form opened on, renaming
  // "Discovery" to "Qualification" announced "Discovery saved". It is handed
  // what the server returned, which is the only version of the record that
  // reflects the write being confirmed. A plain string stays right for a
  // sentence that names a KIND rather than an instance.
  //
  // `NoInfer` so this parameter does not decide what `Updated` is. Inference
  // reads every position at once, and a callback here dragged the type down to
  // the constraint — leaving every caller with an `{ id: string }` that has no
  // name to read. What the record is comes from `update`, which is what
  // actually returns it.
  savedMessage: string | ((updated: NoInfer<Updated>) => string);
  onDone: () => void;
}>) {
  const queryClient = useQueryClient();
  const toast = useToast();
  const head = EDIT_MUTATION_HEAD[recordKey];
  return useMutation({
    mutationKey:
      head === undefined ? undefined : recordId ? [head, recordId] : [head],
    mutationFn: ({
      values,
      rows,
      opened,
    }: {
      values: Record<string, unknown>;
      rows: FormRows;
      // The reading the form prefilled from, carried through the mutation so
      // the write's baseline and version are the ones the contact saw.
      opened?: Record<string, unknown> & { id: string; version?: number };
    }) => update(values, rows, opened),
    onSuccess: (updated) => {
      queryClient.invalidateQueries({ queryKey: [invalidate] });
      queryClient.invalidateQueries({ queryKey: [recordKey, updated.id] });
      // A read WRITTEN FROM this record rather than showing it goes stale on
      // the same write, and says something confident while it does. Derived
      // rather than listed here, so a new one is picked up by every edit form
      // at once.
      for (const queryKey of derivedRecordKeys(recordKey, updated.id)) {
        queryClient.invalidateQueries({ queryKey });
      }
      onDone();
      toast.show(
        typeof savedMessage === "function"
          ? savedMessage(updated)
          : savedMessage,
      );
    },
  });
}

// The edit modal: prefilled from the record's current field values (each
// field's key projected off the record, coerced to a string; a field the
// record doesn't carry starts blank rather than throwing). The screen's
// `update` callback — not this form — builds the PATCH body and attaches
// `ifMatch(record.version)`, so this stays resource-agnostic.
export function EditRecordModal({
  open,
  onClose,
  title,
  fields,
  record,
  pending,
  error,
  fieldRefusals,
  refusedRows,
  refusedAt,
  existing,
  resolveExisting,
  notice,
  onSubmit,
  onValuesChange,
  onDirtyChange,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  title: string;
  fields: CreateField[];
  record: Record<string, unknown> & { id: string; version?: number };
  pending: boolean;
  error: string | null;
  // What the server refused per field, keyed by field key, beside that field.
  fieldRefusals?: ReadonlyMap<string, string>;
  // See RecordFormBody, as `refusedRows` is.
  refusedRows?: ReadonlyMap<string, number>;
  refusedAt?: number;
  existing?: { id: string; code: string } | null;
  resolveExisting?: (code: string, id: string) => Route;
  /** A refusal the caller answers with its own verbs, in place of `error`. */
  notice?: ReactNode;
  // The form's answers, and the record they were PREFILLED FROM.
  //
  // Everything the write compares against has to describe ONE reading: the
  // values on screen, the baseline the diff is taken against, and the version
  // the If-Match carries. `record` is recomputed on every render, so a
  // background refetch mid-edit moves the last two while the first stays as
  // the contact left it — and then the diff reports somebody else's change as
  // this contact's edit, and the fresh version makes the server's concurrency
  // check pass on the write that overwrites it.
  //
  // Carried ON the submit rather than published when it is taken, so it is
  // never a side effect of rendering: a render React discards or replays must
  // not be able to hand a caller a reading the form never showed.
  onSubmit: (
    values: Record<string, string>,
    rows: FormRows | undefined,
    opened: Record<string, unknown> & { id: string; version?: number },
  ) => void;
  // The form's live answers, published so a caller can drive a server read
  // from them. optionsFor cannot do that narrowing, because it is a pure
  // function of the values. See usePublishedValues (create.fields.ts).
  onValuesChange?: (values: Record<string, string>) => void;
  /** The answers differ from the reading they opened on, or a save is out. */
  onDirtyChange?: (dirty: boolean) => void;
}>) {
  const [values, setValues] = useState<Record<string, string>>({});
  usePublishedValues(values, onValuesChange);
  // Repeatable-row fields prefill from the record's current rows (e.g. a
  // company's domains) so an edit starts from the live set rather than blank.
  const [rows, setRows] = useState<FormRows>({});
  // The prefill runs DURING RENDER on the closed→open transition, never in an
  // effect. An effect runs only after the browser has painted the open modal,
  // so for that gap the inputs are on screen — focused and typeable — holding
  // blanks the record's real values have not reached yet. Whatever the user
  // types into that gap is written through empty form state and then thrown
  // away by the prefill that lands a commit later: the field snaps back to the
  // record's old value and Save carries the edit the user never made. Seeding
  // during render removes the gap entirely — the inputs' very first commit
  // already carries the record's values.
  //
  // The transition — not `record`/`fields`, non-primitive props a background
  // refetch or locale change can re-identify while the modal stays open — is
  // what this keys off, so a re-render never wipes what the user is typing.
  // Starts false, not `open`: a modal mounted already open still has to seed.
  const [seededOpen, setSeededOpen] = useState(false);
  // WHICH record the values above belong to. A screen can swap the record
  // under an open dialog without remounting it, and then the form is
  // showing one record's values while the caller's write
  // addresses another. Re-seeding on identity is not the same trade as
  // re-seeding on every render: keeping what the human typed is only worth
  // anything while it is about the record they are still editing.
  const [seededFor, setSeededFor] = useState<string | null>(null);
  // The reading the values were taken from, kept for the write. Set in the
  // same transition as they are, so the three cannot describe different
  // moments of the record.
  const [opened, setOpened] = useState(record);
  // Whether the block below already seeded this render, and why it must not
  // run again when it did.
  //
  // `values` is never CLEARED on close — only replaced on open. So on a reopen
  // it still holds the previous session's answers, and this render they are
  // still the ones in hand: React has not applied the setter above yet. The
  // pass below would read those stale answers as present, skip them, and merge
  // them back over the fresh seed — submitting the old name against the NEW
  // version, which is the version the server checks. A lost update that passes
  // the concurrency test is worse than one that fails it.
  let seededThisRender = false;
  if (open !== seededOpen || (open && record.id !== seededFor)) {
    setSeededOpen(open);
    setSeededFor(open ? record.id : null);
    if (open) {
      // A fresh open starts from the record's current values, never a
      // previous attempt's leftovers.
      setValues(prefillFromRecord(fields, record));
      setRows(prefillRowsFromRecord(fields, record));
      setOpened(record);
      seededThisRender = true;
    }
  }
  // A field list that GREW while the dialog stayed open — the custom-field
  // catalog landing after Edit was pressed. The seed above already covered
  // every field it knew about, so this runs on the renders after it.
  if (open && !seededThisRender) {
    const seeded = seedMissingFields(fields, record, values);
    if (seeded) {
      setValues({ ...values, ...seeded.form });
      // The baseline grows with the form. A field the opening reading never
      // carried would otherwise make a genuine clear compare equal to it and
      // vanish from the patch — see seedMissingFields.
      setOpened((current) => ({ ...current, ...seeded.raw }));
    }
  }

  const dirty =
    open &&
    (pending ||
      !sameEditValue(values, prefillFromRecord(fields, opened)) ||
      !sameEditValue(rows, prefillRowsFromRecord(fields, opened)));
  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);
  const answerless = useAnswerlessRows({ open, dirty, pending, onClose });

  return (
    <>
      <RecordFormBody
        dialog={{ open, title }}
        fields={fields}
        values={values}
        setValues={setValues}
        rows={rows}
        setRows={setRows}
        pending={pending}
        error={error}
        fieldRefusals={fieldRefusals}
        refusedRows={refusedRows}
        refusedAt={refusedAt}
        existing={existing}
        resolveExisting={resolveExisting}
        notice={notice}
        onSubmit={(submitted, submittedRows) =>
          onSubmit(submitted, submittedRows, opened)
        }
        onClose={onClose}
        intent="save"
        answerlessRow={answerless.row}
        unsaved={dirty}
      />
      {answerless.question}
    </>
  );
}

// The whole per-screen edit affordance in one piece: the trigger button, the
// prefilled modal, its open state, and the If-Match update choreography
// (useUpdateRecord above). A screen supplies its label, fields, the record to
// prefill from, and its transport — nothing else.
export function EditAction<Updated extends { id: string }>({
  label,
  fields,
  record,
  update,
  invalidate,
  recordKey,
  savedMessage,
  resolveExisting,
  disabledReasonId,
  labelled,
  action = "edit",
  onValuesChange,
  conflict,
}: Readonly<{
  label: string;
  /**
   * Draw the verb as a row with its words, as a menu row is, not as a bare
   * square. In a list of named actions, a square is the one row a reader must
   * hover to identify. Same `label`, so the two forms cannot name the verb
   * differently.
   */
  labelled?: boolean;
  /** The verb's glyph, where this edit is a narrower one than the record's. */
  action?: ActionKey;
  // Why this action is unavailable, when it is. STATE-4a settles the
  // absent-vs-disabled question by CAUSE: a control blocked by STATE
  // rather than permission — an archived record — stays visible and
  // disabled WITH the reason, because the reason is the information and
  // hiding the control hides a fact the reader needs.
  disabledReasonId?: string;

  fields: CreateField[];
  record: Record<string, unknown> & { id: string; version?: number };
  update: (
    values: Record<string, unknown>,
    rows?: FormRows,
    // The record as it was when this edit OPENED — the same reading the form
    // prefilled from. The If-Match version and any diff baseline come from
    // here, never from the live prop: it is taken as the `opened` argument on
    // EditRecordModal's onSubmit.
    opened?: Record<string, unknown> & { id: string; version?: number },
  ) => Promise<Updated>;
  invalidate: string;
  recordKey: string;
  // What the reader is told once it has landed. See `useUpdateRecord`.
  savedMessage: string | ((updated: NoInfer<Updated>) => string);
  // Symmetric with CreateAction's dedupe link — edit rarely collides, but the
  // API stays uniform for the screens that adopt it.
  resolveExisting?: (code: string, id: string) => Route;
  // See CreateConflict.
  conflict?: CreateConflict;
  // The form's live answers, for a screen whose field list depends on them —
  // a dependent picker whose options only the server can narrow. See
  // usePublishedValues (create.fields.ts).
  onValuesChange?: (values: Record<string, string>) => void;
}>) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  const shown = useSettledOpen(editing, catalogOfRecord(recordKey));
  const mutation = useUpdateRecord<Updated>({
    update: (values, rows, opened) => update(values, rows, opened),
    invalidate,
    recordKey,
    recordId: record.id,
    savedMessage,
    onDone: () => setEditing(false),
  });
  const existing =
    mutation.error instanceof ProblemError
      ? problemExistingId(mutation.error.problem)
      : null;
  const open = () => {
    mutation.reset();
    setEditing(true);
  };
  return (
    <>
      {/* Square in a header: a pencil is the one glyph every reader already
          knows, and "Edit" beside it would spend a header's width on four
          record pages. The caller's wording ("Edit deal") stays as the name,
          spoken and shown on hover. */}
      {labelled ? (
        <Button
          action={action}
          reasonId={disabledReasonId}
          onClick={open}
          pending={editing && !shown}
          data-testid="edit-record"
        >
          {label}
        </Button>
      ) : (
        <IconAction
          label={label}
          action={action}
          reasonId={disabledReasonId}
          onClick={open}
          pending={editing && !shown}
          testId="edit-record"
        />
      )}
      <EditRecordModal
        open={shown}
        onClose={() => setEditing(false)}
        title={label}
        fields={fields}
        record={record}
        pending={mutation.isPending}
        {...refusedSave(mutation, fields, t, conflict)}
        existing={existing}
        resolveExisting={resolveExisting}
        onValuesChange={onValuesChange}
        onSubmit={(values, rows, opened) =>
          mutation.mutate({ values, rows: rows ?? {}, opened })
        }
      />
    </>
  );
}

type RefusedWrite = Readonly<{
  error: unknown;
  isError: boolean;
  submittedAt: number;
  variables?: Readonly<{ values?: Readonly<Record<string, unknown>> }>;
}>;

// A refused save as EditRecordModal says it. Each sentence stands beside the
// field or row it names; only what no field claims goes to the foot.
export function refusedSave(
  write: RefusedWrite,
  fields: readonly CreateField[],
  t: (key: MessageKey) => string,
  conflict?: CreateConflict,
) {
  const sent = typedValues(write.variables?.values);
  const refused = fieldRefusals(write.error, fields, t, conflict, sent);
  return {
    error: write.isError && !refused.allPlaced ? refused.rest : null,
    fieldRefusals: refused.byField,
    refusedRows: refused.rows,
    refusedAt: write.isError ? write.submittedAt : undefined,
  };
}

// The form's own answers out of a write's variables, which a screen may widen.
function typedValues(
  values: Readonly<Record<string, unknown>> = {},
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(values).flatMap(([key, value]) =>
      typeof value === "string" ? [[key, value]] : [],
    ),
  );
}

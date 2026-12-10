export {
  joinMultiselectValue,
  splitMultiselectValue,
} from "./create.multiselect";

import { Plus } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { useIdempotencyKey } from "../api/idempotencykey";
import { Button } from "../design-system/atoms";
import { useActionGlyph } from "../design-system/button";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import type { RequiredGrant } from "../lib/capability";
import { writeFailureKey } from "../lib/connectivity";
import { binding, shortcutTip } from "../lib/keymap";
import { leaveReservedPage, replaceReservedPage } from "../lib/listreturn";
import {
  ProblemError,
  problemCodeOf,
  problemExistingId,
  problemStatus,
} from "../lib/problem";
import { problemRequestId } from "../lib/problembody";
import { PROBLEM_CODE_COPY } from "../lib/problemcodecopy";
import type { Route, Screen } from "../lib/router";
import { recordNounKey } from "../lib/searchkinds";
import { useShortcutAria } from "../lib/shortcuts";
import { useAddressWriters } from "../lib/urlstate";
import { useActionRefusal, useMeSettled } from "../lib/writerefusal";
import { catalogOfScreen, useSettledOpen } from "./create.dialog";
import "./create.css";
import "../design-system/querystates.css";

// The shared create-record form: each screen declares its fields and keeps its
// transport. A refusal stands on the field it names, in the reader's words.
import {
  type CreateField,
  createDefaults,
  type FormRows,
  keepUnsubmitted,
  keepUnsubmittedRows,
  usePublishedValues,
} from "./create.fields";
import { RecordFormBody } from "./create.form";
import { type CreateTransport, useCreateRecord } from "./create.record";
import {
  type CreateConflict,
  type FieldRefusals,
  fieldRefusals,
} from "./create.refusals";

export { fieldControl } from "./create.controls";
export {
  answerless,
  type CreateField,
  type CreateFieldOption,
  dayOutOfRange,
  type FormRow,
  type FormRows,
  type FormSection,
  fieldLabel,
  fieldOptions,
  inlineTextKind,
  keepUnsubmitted,
  type SubField,
  submittedValues,
  usePublishedValues,
  visibleFields,
} from "./create.fields";
export { RecordFormBody, SUBMIT_COPY, type SubmitIntent } from "./create.form";
export {
  type CreateTransport,
  useCreateRecord,
} from "./create.record";
export type { CreateConflict } from "./create.refusals";

// The whole per-screen create affordance in one piece: the button, the modal,
// its open state, and the post-create choreography. A list screen supplies
// its label, fields, and transport — nothing else.
export function CreateAction<Created extends { id: string }>({
  label,
  title,
  fields,
  create,
  invalidate,
  screen,
  listCreate,
  resolveExisting,
  stay = false,
  aboutId,
  onCreated,
  onValuesChange,
  testId,
  requires,
  refusedReason,
  refusalId,
  link,
  refusalNotice,
  conflict,
  existingLink,
  header,
  submitLabel,
  another,
  primary,
}: Readonly<{
  label: string;
  // The dialog's title, where it says more than the verb that opens it.
  title?: string;
  fields: CreateField[];
  // See CreateConflict.
  conflict?: CreateConflict | readonly CreateConflict[];
  // The way to the record a conflict collided with, under its field.
  existingLink?: (existing: { id: string; code: string }) => ReactNode;
  // See RecordFormBody.
  header?: (values: Record<string, string>, rows: FormRows) => ReactNode;
  submitLabel?: MessageKey;
  // A second verb whose save empties the form for the next record.
  another?: Readonly<{ label: MessageKey }>;
  // Draws the verb filled, as a list head's primary action.
  primary?: boolean;
  // Draws the verb as a card's text link. See NewRecordButton.
  link?: boolean;
  // The grant the create asks, so no form opens that its save would refuse.
  // A seat without it sees the verb refused: hidden reads as "nothing to add".
  requires: RequiredGrant;
  // A refusal the caller knows beside the grant, with its own sentence; it
  // refuses the verb whatever the grant says.
  refusedReason?: string;
  // The id of a sentence already on the page saying why, for a header where
  // several verbs are refused by one fact.
  refusalId?: string;
  // The form's live answers, for a screen whose field list depends on them —
  // a dependent picker whose options only the server can narrow. See
  // usePublishedValues.
  onValuesChange?: (values: Record<string, string>) => void;
  // One key per attempt, renewed once the record exists or the dialog reopens.
  // A double press answers the first record; a resend with `extra` takes a new key.
  create: CreateTransport<Created>;
  // A refusal this screen answers with its own verbs, or null for the
  // ordinary error line. `resend` sends the last submit again with `extra`.
  refusalNotice?: (
    error: unknown,
    resend: (extra: Record<string, unknown>) => void,
    pending: boolean,
  ) => ReactNode | null;
  invalidate: string;
  screen: Screen;
  // A list's form is its address `#/<screen>/new`, so closing it leaves that address.
  listCreate?: Readonly<{ open: boolean }>;
  // What was created, for a caller that reports it — the toast naming each
  // saved record is the only feedback a form that never closes gives.
  onCreated?: (created: Created, saved: Readonly<{ another: boolean }>) => void;
  // Names this button when a screen carries two of them. See NewRecordButton.
  testId?: string;
  // See useCreateRecord: keep the reader on this record when what was created
  // belongs TO it rather than being somewhere to go.
  stay?: boolean;
  // See useCreateRecord: the record this create is about, when it is not the
  // record being created.
  aboutId?: string;
  // A duplicate (409): the route to the collided record, from the problem's
  // code and its id. Without it the "view existing" link never shows.
  resolveExisting?: (code: string, id: string) => Route;
}>) {
  const t = useT();
  const grantRefusal = useActionRefusal(requires);
  const refusal = refusedReason ?? grantRefusal;
  const refused = refusal !== undefined;
  const reason = refusalId === undefined ? refusal : undefined;
  // No form opens before /me has settled: what it says decides the refusal.
  const settled = useMeSettled();
  const [creating, setCreating] = useState(listCreate?.open ?? false);
  if (creating && refused) {
    setCreating(false);
  }
  const writers = useAddressWriters();
  // A refused create at its list's own address leaves it, as Cancel would,
  // so the address does not keep promising a form.
  const refusedAtAddress = refused && listCreate?.open === true;
  useEffect(() => {
    if (refusedAtAddress) {
      leaveReservedPage(screen, writers);
    }
  }, [refusedAtAddress, screen, writers]);
  const shown = useSettledOpen(creating, catalogOfScreen(screen));
  // Counts this session's saves, which empties the form between them. Not a
  // boolean: two saves in a row must read as two distinct clears.
  const [saved, setSaved] = useState(0);
  const { key: idempotencyKey, renew } = useIdempotencyKey();
  // Which opening of the form is on screen. A save that answers after its
  // form was closed, or closed and opened again, must not close the new one.
  const opening = useRef(0);
  const mutation = useCreateRecord({
    create,
    invalidate,
    screen,
    stay,
    aboutId,
    onDone: (session, saveAnother) => {
      if (session !== opening.current) {
        return;
      }
      renew();
      if (saveAnother) {
        setSaved((n) => n + 1);
        return;
      }
      // Not a step back: it lands a task later, after the jump to the new
      // record, and would undo it.
      close(replaceReservedPage);
    },
    onCreated,
  });
  function close(leave: typeof leaveReservedPage) {
    opening.current += 1;
    setCreating(false);
    if (listCreate) {
      leave(screen, writers);
    }
  }
  const existing =
    mutation.error instanceof ProblemError
      ? problemExistingId(mutation.error.problem)
      : null;
  const fieldRefused = fieldRefusals(
    mutation.error,
    fields,
    t,
    conflict,
    mutation.variables?.values,
  );
  const notice = mutation.isError
    ? refusalNotice?.(
        mutation.error,
        (extra) => {
          const last = mutation.variables;
          // Another body under the spent key is refused by the server.
          if (last) {
            mutation.mutate({ ...last, extra, idempotencyKey: renew() });
          }
        },
        mutation.isPending,
      )
    : null;
  return (
    <>
      <NewRecordButton
        label={label}
        onClick={() => {
          renew();
          opening.current += 1;
          // A refusal from an earlier opening is about words no longer there.
          mutation.reset();
          setCreating(true);
        }}
        testId={testId}
        pending={creating && !shown}
        reason={reason}
        reasonId={refused ? refusalId : undefined}
        link={link}
        primary={primary}
        opensOnCreateKey={listCreate !== undefined}
      />
      <CreateRecordModal
        // A refusal that lands while the dialog is open closes it. A verb the
        // reader may no longer take must not stay one press from the server.
        open={shown && settled && !refused}
        onClose={() => close(leaveReservedPage)}
        title={title ?? label}
        fields={fields}
        pending={mutation.isPending}
        error={
          mutation.isError ? footLine(mutation.error, fieldRefused, t) : null
        }
        fieldRefusals={fieldRefused.byField}
        refusedAt={mutation.isError ? mutation.submittedAt : undefined}
        existing={existing}
        resolveExisting={resolveExisting}
        existingLink={existingLink}
        existingAt={existingLink ? fieldRefused.conflictAt : undefined}
        notice={notice}
        header={header}
        recordNoun={recordNounKey(requires.object)}
        submitLabel={submitLabel}
        another={another}
        resetToken={saved}
        onValuesChange={onValuesChange}
        onSubmit={(values, rows, submit) =>
          mutation.mutate({
            values,
            rows: rows ?? {},
            idempotencyKey,
            session: opening.current,
            another: submit?.another === true,
          })
        }
      />
    </>
  );
}

export function NewRecordButton({
  label,
  onClick,
  testId = "new-record",
  pending,
  reason,
  reasonId,
  link,
  primary,
  opensOnCreateKey = false,
}: Readonly<{
  label: string;
  onClick: () => void;
  // A record page card's header link ("New deal"): text only, no plus glyph.
  link?: boolean;
  // Filled, as a list head's primary action.
  primary?: boolean;
  // A screen that carries two create buttons names each, since one shared id
  // would make both unaddressable.
  testId?: string;
  pending?: boolean;
  reason?: string;
  reasonId?: string;
  opensOnCreateKey?: boolean;
}>) {
  const createKey = useShortcutAria("create");
  const t = useT();
  // Folded into a list head's menu, the menu's glyph stands in for the plus.
  const menuGlyph = useActionGlyph("create");
  const keyShortcut = opensOnCreateKey ? createKey : undefined;
  return (
    <Button
      onClick={onClick}
      data-testid={testId}
      pending={pending}
      reason={reason}
      reasonId={reasonId}
      variant={link ? "link" : primary ? "primary" : undefined}
      aria-keyshortcuts={keyShortcut}
      title={
        keyShortcut === undefined
          ? undefined
          : shortcutTip(label, binding("create").keys, t)
      }
    >
      {link ? (
        label
      ) : (
        <>
          {menuGlyph ?? <Plus aria-hidden />} {label}
        </>
      )}
    </Button>
  );
}

export function CreateRecordModal({
  open,
  onClose,
  title,
  fields,
  pending,
  error,
  fieldRefusals,
  refusedAt,
  existing,
  resolveExisting,
  notice,
  onSubmit,
  onValuesChange,
  resetToken = 0,
  existingLink,
  existingAt,
  header,
  recordNoun,
  submitLabel,
  another,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  title: string;
  fields: CreateField[];
  pending: boolean;
  error: string | null;
  fieldRefusals?: ReadonlyMap<string, string>;
  refusedAt?: number;
  existing?: { id: string; code: string } | null;
  resolveExisting?: (code: string, id: string) => Route;
  notice?: ReactNode;
  onSubmit: (
    values: Record<string, string>,
    rows?: FormRows,
    submit?: Readonly<{ another: boolean }>,
  ) => void;
  // See RecordFormBody.
  existingLink?: (existing: { id: string; code: string }) => ReactNode;
  existingAt?: string;
  header?: (values: Record<string, string>, rows: FormRows) => ReactNode;
  recordNoun?: MessageKey;
  submitLabel?: MessageKey;
  another?: Readonly<{ label: MessageKey }>;
  // The form's live answers, for a caller driving a server read from them.
  onValuesChange?: (values: Record<string, string>) => void;
  // Bumped after a save that keeps the form open; the seeding below treats it
  // as a fresh open. A number, not a callback: the reset happens during render.
  resetToken?: number;
}>) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [rows, setRows] = useState<FormRows>({});
  // What the last submit carried, so a reset can tell the saved record's words
  // apart from words typed after it while the save was still in flight.
  const [submitted, setSubmitted] = useState<Record<string, string>>({});
  const [submittedRows, setSubmittedRows] = useState<FormRows>({});
  // Seeded DURING RENDER on the closed→open transition, not in an effect (see
  // EditRecordModal), nor on `fields`, which a refetch renews, wiping input.
  // Starts false, not `open`: a modal mounted already open still has to seed.
  const [seededOpen, setSeededOpen] = useState(false);
  const [seededReset, setSeededReset] = useState(resetToken);
  usePublishedValues(values, onValuesChange);
  const reopened = open !== seededOpen;
  const cleared = open && resetToken !== seededReset;
  if (reopened || cleared) {
    setSeededOpen(open);
    setSeededReset(resetToken);
    if (open) {
      // A fresh open starts from the fields' defaults, never from a
      // previous attempt's leftovers.
      const defaults = createDefaults(fields);
      // A form kept open clears only what the save carried: words typed while
      // it was in flight belong to the next record.
      setValues((current) =>
        reopened ? defaults : keepUnsubmitted(current, submitted, defaults),
      );
      setRows((current) =>
        reopened ? {} : keepUnsubmittedRows(current, submittedRows),
      );
    }
  }

  return (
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
      refusedAt={refusedAt}
      existing={existing}
      resolveExisting={resolveExisting}
      notice={notice}
      existingLink={existingLink}
      existingAt={existingAt}
      header={header}
      recordNoun={recordNoun}
      submitLabel={submitLabel}
      another={another}
      onSubmit={(sent, sentRows, submit) => {
        setSubmitted(sent);
        setSubmittedRows(sentRows ?? {});
        onSubmit(sent, sentRows, submit);
      }}
      onClose={onClose}
      intent="create"
      resetToken={resetToken}
    />
  );
}

// What the form's foot says of a refusal no field stands beside.
function footLine(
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

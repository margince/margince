import {
  LIFECYCLE_LABELS,
  LIFECYCLE_OPTIONS,
} from "../../format/companylifecycle";
import { formatNumber } from "../../format/format";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { isUuid } from "../../lib/uuid";

// Re-exported so the surfaces that read the map by name keep their import, and
// so this file stays the one place a reader looks for approval-kind vocabulary.
export {
  approvalKindLabel,
  approvalLabel,
  humanizeKind,
  KIND_LABEL,
} from "../../lib/approvalkindlabel";

// What a reader may CHANGE before accepting, per kind.
//
// The inline editor's default is every string field of the proposed_change,
// rendered as a text box. That default is right for a rename — the value IS
// prose — and wrong for a proposal built out of identifiers and enums. Editing
// `company_id` re-aims the proposal at another record, and the server
// refuses that (assertSameEntityRefs); editing `proposed_lifecycle` by typing
// produces an invalid stage, and the server refuses that too. Both refusals
// are correct and neither is a thing to show a reader who was only trying to
// answer the question in front of them.
//
// So a kind may declare which fields it offers and what each one accepts. A
// kind that declares nothing keeps the default, which is why adding this
// changed no existing surface.
export type EditableField =
  | { readonly field: string; readonly as: "text"; readonly label?: MessageKey }
  | {
      readonly field: string;
      /**
       * The colleague who will do the work. Empty keeps it with whoever is
       * accepting; the server checks the chosen colleague can hold tasks.
       */
      readonly as: "doer";
      readonly label?: MessageKey;
    }
  | {
      readonly field: string;
      /**
       * A date-only wire value. It gets the calendar control rather than a text
       * box: the payload wants `2026-09-27`, and a reader typing the date the
       * way they say it out loud writes something the server refuses.
       */
      readonly as: "date";
      readonly label?: MessageKey;
    }
  | {
      readonly field: string;
      /**
       * Prose that runs to paragraphs rather than a line. An email body in a
       * single-line input is technically editable and practically unreadable:
       * the reader can see about eight words of what they are being asked to
       * put their name on.
       */
      readonly as: "textarea";
      readonly label?: MessageKey;
    }
  | {
      readonly field: string;
      readonly as: "choice";
      /**
       * What the field is CALLED. The wire name is a payload path, not a
       * caption — without this the editor asks a reader to set
       * "proposed_lifecycle".
       */
      readonly label?: MessageKey;
      readonly options: readonly string[];
      /**
       * What each option is CALLED. Without it the editor offers the wire
       * enum, so a German inbox asks a reader to choose "former_customer".
       * Optional so a choice field whose values are already words needs
       * nothing.
       */
      readonly optionLabels?: Readonly<Record<string, MessageKey>>;
    };

export const EDITABLE_FIELDS: Readonly<
  Record<string, readonly EditableField[]>
> = {
  // The stage is the whole question. Everything else in the payload — which
  // account, which signal, the stage it is in now — is what the question is
  // ABOUT, and a reader who disagrees with any of that says no rather than
  // editing it into a different question.
  lifecycle_change: [
    {
      field: "proposed_lifecycle",
      as: "choice",
      label: "company.lifecycle",
      // Live is not offered: an approval runs as the system, and only a
      // signed-in person may set an account live.
      options: LIFECYCLE_OPTIONS.filter((stage) => stage !== "live"),
      optionLabels: LIFECYCLE_LABELS,
    },
  ],
  // An automation-composed email waiting for a human to read, correct and
  // release. The words are the whole question, so both of them are offered.
  //
  // Declaring the fields also NARROWS what the editor shows, and here that is
  // the point rather than a side effect: the payload also carries the
  // addressee, the consent purpose and the anchor, and every one of those is
  // something the approver is agreeing TO rather than something to retype. The
  // server refuses an edited anchor outright (it is an entity reference, and
  // edit scope pins those), so offering it would only invite a refusal.
  // A LinkedIn match is answered with its two boxes, never by retyping the
  // export's strings: the server refuses an edit to anything else.
  linkedin_match: [],
  // A handover is answered yes or no. The note is the asker's words, and the
  // rest names who gives and who receives, which the server will not let an
  // edit change.
  ownership_transfer: [],
  // A share request is answered yes or no; its fields name the records.
  contact_share: [],
  // An edit access request is answered yes or no; its fields name the parties.
  edit_access: [],
  mail_share: [],
  legal_review_request: [],
  // An employer change is answered yes or no; the server refuses an edit.
  employer_change: [],
  // A proposal-stage question is answered yes or no; the stage is not retyped.
  deal_proposal_stage: [],
  // An amount or stage proposal is accepted or declined as it stands.
  deal_change_proposal: [],
  // The owner keeps, changes or clears the captured day.
  task_due_date: [
    { field: "due_date", as: "date", label: "approval.field.due_date" },
  ],
  held_draft: [
    { field: "subject", as: "text", label: "decision.draftSubject" },
    { field: "body", as: "textarea", label: "decision.draftBody" },
  ],
  // The promise's wording and its day are the reader's to correct. The rest —
  // who made it, the quoted words, the key that remembers it — is what the
  // reader is agreeing to, not something to retype.
  commitment_task: [
    { field: "summary", as: "text", label: "approval.field.step" },
    { field: "due_date", as: "date", label: "approval.field.due_date" },
    { field: "doer_id", as: "doer", label: "approval.field.doer" },
  ],
  // The overnight follow-up task: its words, its day and who does it. The deal
  // and the evidence are what the reader agrees to, not fields to retype.
  deal_follow_up: [
    { field: "subject", as: "text", label: "approval.field.task" },
    { field: "body", as: "textarea", label: "approval.field.note" },
    { field: "due_date", as: "date", label: "approval.field.due_date" },
    { field: "doer_id", as: "doer", label: "approval.field.doer" },
  ],
  // The date is the entire question, and it is the only thing here a contact may
  // change. Undeclared, the generic editor offered every string in the payload:
  // the deal's uuid as a text box to retype, the server's own reason sentence
  // as if it were the reader's to rewrite, and the previous date beside the
  // proposed one with nothing saying which was which.
  close_date_correction: [
    {
      field: "expected_close_date",
      as: "date",
      label: "approval.field.expected_close_date",
    },
  ],
  // Every flattened field here is a display copy of the card the server
  // parsed (vcardCreateProposal's Entry), and the create reads only that
  // nested struct — never the flattened strings a generic editor would offer
  // back. An edit to any of them would silently do nothing, so none is
  // offered rather than each looking like a live field that quietly is not.
  vcard_create: [],
};

// What the inline editor offers for one proposal. The default is every string
// field that is not a record id. A kind with an EDITABLE_FIELDS policy gets only
// the fields it named, in the shape it named them.
export function editableStrings(
  kind: string,
  change: Readonly<Record<string, unknown>>,
): EditableField[] {
  if (kind === "commitment_task" && typeof change.existing_task_id === "string")
    return [];
  // Own-property only: a kind spelled `constructor` must not find a prototype member.
  const declared = Object.hasOwn(EDITABLE_FIELDS, kind)
    ? EDITABLE_FIELDS[kind]
    : undefined;
  if (declared) {
    // A field the payload lacks is skipped: offering it would add a path on
    // approve, and the server refuses an added path.
    return declared.filter((entry) => typeof change[entry.field] === "string");
  }
  // A record id is never prose, and the server refuses an edit that moves one.
  return Object.entries(change)
    .filter(
      (entry): entry is [string, string] =>
        typeof entry[1] === "string" && !isUuid(entry[1]),
    )
    .map(([field]) => ({ field, as: "text" }) as const);
}

// The fields of a staged mail that may not go out blank.
export function requiredMailFields(
  isMail: boolean,
  fields: readonly EditableField[],
): string[] {
  return isMail
    ? fields
        .map((entry) => entry.field)
        .filter((field) => field === "subject" || field === "body")
    : [];
}

// An approval the reader can only answer yes or no offers no Edit, on every
// surface that shows it.
export function approvalEditable(
  kind: string,
  change: Readonly<Record<string, unknown>> | null | undefined,
): boolean {
  return editableStrings(kind, change ?? {}).length > 0;
}

// A rate proposal's apply re-reads the sheet, so its lost race is answered by
// a fresh refresh rather than by staging the same proposal again.
export function decisionSkewKey(kind: string | null): MessageKey {
  return kind === "fx_rate_proposal"
    ? "decision.fxRateMoved"
    : "decision.versionSkew";
}

export function approvalAcceptLabel(
  kind: string | undefined,
  plural: PluralTranslator,
  fallback: string,
  locale: Locale,
  count = 1,
  genericAction = false,
): string {
  if (kind !== "commitment_task" || genericAction) return fallback;
  return plural("approval.commitment.createTask", count, {
    count: formatNumber(count, locale),
  });
}

export function approvalExpiryLabel(
  kind: string | undefined,
  countdown: string,
  t: Translator,
): string {
  return t(
    kind === "commitment_task"
      ? "approval.commitment.proposalExpiresIn"
      : "decision.expiresIn",
    { countdown },
  );
}

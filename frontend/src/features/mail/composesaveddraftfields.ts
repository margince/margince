// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { paragraphsFrom } from "../../design-system/richtext";
import { localDateTimeValue } from "../../format/calendarday";
import { stable } from "../../format/collate";
import { addressKey } from "../../lib/addresskey";
import type { MailDraft } from "../../lib/maildraft";
import { distinctAddressLines } from "./composeaddresslist";
import type { ChosenFile } from "./composeattachments";
import { countriesOnMessage, sameCountries } from "./composecountries";
import type { Grounding } from "./composedraftcall";
import type { ComposeFields } from "./composefields";
import {
  groundedFiling,
  type SavedDraftFields,
} from "./composesaveddraftcalls";
import { sameScheduleSource, scheduleSourceOf } from "./composeschedule";

/** What the composer holds that a saved draft keeps. */
export function savedFieldsOf(
  fields: ComposeFields,
  files: readonly ChosenFile[],
  filing: Partial<Grounding> | null,
  overrideExplanation = "",
): SavedDraftFields {
  return {
    overrideExplanation,
    to: fields.to,
    cc: fields.cc,
    bcc: fields.bcc,
    recipientCountries: fields.countries.stated,
    fromConnectionId: fields.from.connectionId,
    subject: fields.subject,
    body: fields.body,
    html: fields.html,
    files,
    context: fields.context,
    sendAt: fields.sendAt,
    sendSchedule: fields.sendSchedule,
    editorState: {
      ...fields.editorState,
      filing: selectedFiling(filing),
    },
  };
}

function selectedFiling(filing: Partial<Grounding> | null) {
  const selection: components["schemas"]["MailDraftGround"][] = [];
  if (filing?.dealId)
    selection.push({ anchor_type: "deal", anchor_id: filing.dealId });
  if (filing?.projectId)
    selection.push({ anchor_type: "project", anchor_id: filing.projectId });
  return selection;
}

/** What a saved draft puts back in the composer. */
export function fieldsOfDraft(draft: MailDraft): SavedDraftFields {
  return {
    ...distinctAddressLines(draft),
    subject: draft.subject,
    body: draft.body,
    html: draft.html_body ?? paragraphsFrom(draft.body),
    files: (draft.attachments ?? []).map((file) => ({
      id: file.id,
      filename: file.filename,
      byteSize: file.byte_size,
    })),
    context: draft.communication_context ?? "",
    overrideExplanation: draft.override_explanation ?? "",
    recipientCountries: draft.recipient_countries ?? [],
    fromConnectionId: draft.from_connection_id ?? "",
    sendAt:
      draft.scheduled_intent?.wall_clock ??
      (draft.scheduled_at && draft.scheduled_tz
        ? localDateTimeValue(draft.scheduled_at, draft.scheduled_tz)
        : ""),
    sendSchedule: scheduleSourceOf(draft),
    editorState: draft.editor_state,
    grounding: (draft.grounding ?? []).map((ground) => ({
      type: ground.anchor_type,
      id: ground.anchor_id,
    })),
  };
}

function sameList(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((value, index) => value === b[index]);
}

const filingKeys = (fields: SavedDraftFields) =>
  (
    fields.editorState?.filing ??
    selectedFiling(groundedFiling(fields.grounding))
  )
    .map((ground) => `${ground.anchor_type}:${ground.anchor_id}`)
    .sort(stable);

function sameEditorState(
  a: SavedDraftFields["editorState"],
  b: SavedDraftFields["editorState"],
) {
  return (
    (a?.intent ?? "") === (b?.intent ?? "") &&
    (a?.ai_generated ?? false) === (b?.ai_generated ?? false) &&
    (a?.ai_disclosure ?? "") === (b?.ai_disclosure ?? "") &&
    a?.voice_profile_version === b?.voice_profile_version &&
    (a?.voice_degraded ?? false) === (b?.voice_degraded ?? false) &&
    (a?.served_body ?? "") === (b?.served_body ?? "") &&
    a?.language === b?.language
  );
}

const idsOf = (files: readonly ChosenFile[]) => files.map((file) => file.id);

// Mirrors the server's canonical address (`canonicalAddresses`, activities):
// trimmed, lower case, blanks dropped.
const canonical = (line: readonly string[]) =>
  line.map(addressKey).filter((address) => address !== "");

const sameLine = (a: readonly string[], b: readonly string[]) =>
  sameList(canonical(a), canonical(b));

// Only statements about addresses on the draft count, as the server keeps only those.
const onDraft = (fields: SavedDraftFields) =>
  countriesOnMessage(fields.recipientCountries ?? [], [
    ...fields.to,
    ...fields.cc,
    ...fields.bcc,
  ]);

export function sameFields(a: SavedDraftFields, b: SavedDraftFields): boolean {
  return (
    sameLine(a.to, b.to) &&
    sameLine(a.cc, b.cc) &&
    sameLine(a.bcc, b.bcc) &&
    a.subject === b.subject &&
    a.body === b.body &&
    a.html === b.html &&
    sameList(idsOf(a.files), idsOf(b.files)) &&
    a.context === b.context &&
    (a.overrideExplanation ?? "") === (b.overrideExplanation ?? "") &&
    (a.fromConnectionId ?? "") === (b.fromConnectionId ?? "") &&
    sameCountries(onDraft(a), onDraft(b)) &&
    a.sendAt === b.sendAt &&
    sameScheduleSource(a.sendSchedule, b.sendSchedule) &&
    sameList(filingKeys(a), filingKeys(b)) &&
    sameEditorState(a.editorState, b.editorState)
  );
}

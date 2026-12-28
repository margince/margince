import type { components } from "../api/schema";
import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { dealCloseOutcome } from "./approvalpreview";

// What a staged proposal is, in words a reader recognises.
//
// `approval.kind` is a wire enum — `site_lead`, `fx_rate_proposal` — and it was
// rendered verbatim wherever a proposal was listed. A reader deciding whether
// to accept twenty-five of something needs to know what that something is, and
// snake_case in the German UI is not a translation of anything.
//
// The set is the approvals module's grant maps, and this map is pinned against
// them by backend/gates/frontendvocabularymirrors_test.go, which DERIVES the corpus
// rather than restating it. The gate this replaced compared against a list
// hand-copied into the frontend's own test, and a mirror of a mirror agrees
// with itself: eleven stageable kinds had no label and two labels named kinds
// the server had already dropped.
//
// What holds a kind to those maps is the compose-side census over every
// production staging site, not the staging writer itself — that one inserts
// the kind it is handed. So this map covers what the product stages, and the
// fallback below is what a kind reaching a reader some other way gets.
//
// A kind that still slips through falls back to its own words rather than its
// identifier: it must degrade to "site lead", never to a token that only makes
// sense to whoever wrote the server.

export const KIND_LABEL: Readonly<Record<string, MessageKey>> = {
  advance_deal: "approval.kind.advance_deal",
  progress_deal: "approval.kind.advance_deal",
  promote_lead: "approval.kind.promote_lead",
  archive_record: "approval.kind.archive_record",
  merge_members: "approval.kind.merge_members",
  merge_records: "approval.kind.merge_records",
  // Not a second spelling of merge_records: that folds one RECORD into another
  // and keeps a pointer home, this folds a vocabulary WORD and releases its
  // name for good. The label says which word survives, because that is the
  // half a reader has to check before releasing it.
  merge_tags: "approval.kind.merge_tags",
  archive_tag: "approval.kind.archive_tag",
  set_up_partner: "approval.kind.set_up_partner",
  change_record_parts: "approval.kind.change_record_parts",
  update_record: "approval.kind.update_record",
  create_record: "approval.kind.create_record",
  send_email: "approval.kind.send_email",
  // Named for what the reader has to DO, not for what produced it: the row is
  // an email waiting to be read and released, and "held draft" describes its
  // state in a queue rather than the decision in front of them.
  held_draft: "approval.kind.held_draft",
  invite_meeting: "approval.kind.invite_meeting",
  book_meeting: "approval.kind.book_meeting",
  coldstart: "approval.kind.coldstart",
  // Not a change to a record — a question about a credential's volume, which is
  // why its label says what a yes DOES rather than naming an object.
  volume_release: "approval.kind.volume_release",
  enrich: "approval.kind.enrich",
  deepread: "approval.kind.deepread",
  linkedin_match: "approval.kind.linkedin_match",
  site_lead: "approval.kind.site_lead",
  close_date_correction: "approval.kind.close_date_correction",
  // A proposal went out on the deal; the owner decides whether it moves to the
  // proposal stage. Nothing moves until they accept.
  deal_proposal_stage: "approval.kind.deal_proposal_stage",
  // The reviewed deal re-run proposes an amount or stage change to the owner.
  deal_change_proposal: "approval.kind.deal_change_proposal",
  deal_follow_up: "approval.kind.deal_follow_up",
  capture_counterparty: "approval.kind.capture_counterparty",
  // A colleague asks the owner to share a contact capture kept private.
  contact_share: "approval.kind.contact_share",
  legal_review_request: "approval.kind.legal_review_request",
  task_due_date: "approval.kind.task_due_date",
  employer_change: "approval.kind.employer_change",
  // A colleague asks the owner to hand over a contact or company.
  ownership_transfer: "approval.kind.ownership_transfer",
  // A colleague asks the owner for edit access; the owner stays the owner.
  edit_access: "approval.kind.edit_access",
  // A colleague asks the mailbox holder to share an email conversation.
  mail_share: "approval.kind.mail_share",
  company_name_promotion: "approval.kind.company_name_promotion",
  vcard_create: "approval.kind.vcard_create",
  lifecycle_change: "approval.kind.lifecycle_change",
  // Retired: nothing stages it, but decided cards still carry it.
  transcript_proposal: "approval.kind.transcript_proposal",
  // Retired the same way: a waiting card can still be rejected.
  stage_progression: "approval.kind.stage_progression",
  commitment_task: "approval.kind.commitment_task",
  fx_rate_proposal: "approval.kind.fx_rate_proposal",
  disqualify_lead: "approval.kind.disqualify_lead",
  demote_lead: "approval.kind.demote_lead",
  advance_project_phase: "approval.kind.advance_project_phase",
  assign_owner: "approval.kind.assign_owner",
  communication_review: "approval.kind.communication_review",
  commit_import: "approval.kind.commit_import",
  emit_flow_event: "approval.kind.emit_flow_event",
  relink_activity: "approval.kind.relink_activity",
  relink_thread: "approval.kind.relink_thread",
  relink_activities: "approval.kind.relink_activities",
  // Distinct from held_draft above, and not a second spelling of it: that one
  // is a reply automation COMPOSED and is waiting to be sent, this one is a
  // message that was already scheduled and got stopped. Different lifecycles,
  // so different words.
  scheduled_send_held: "approval.kind.scheduled_send_held",
  send_company_email: "approval.kind.send_company_email",
  send_message: "approval.kind.send_message",
};

/** humanize turns an unmapped wire enum into readable words. */
export function humanizeKind(kind: string): string {
  return kind.replaceAll("_", " ");
}

export function approvalKindLabel(kind: string, t: Translator): string {
  const key = KIND_LABEL[kind];
  return key ? t(key) : humanizeKind(kind);
}

// approvalLabel names one request's action. A deal move that closes the deal
// says so; "Advance deal" over a close-as-lost tells the reader the opposite.
type ApprovalPreview = components["schemas"]["ApprovalPreview"];

export function approvalLabel(
  approval: Readonly<{
    kind: string;
    preview?: ApprovalPreview | null;
    proposed_change?: Readonly<Record<string, unknown>> | null;
  }>,
  t: Translator,
): string {
  if (approval.kind === "advance_deal" || approval.kind === "progress_deal") {
    const outcome = dealCloseOutcome(
      approval.preview,
      approval.proposed_change,
    );
    if (outcome === "won") return t("approval.kind.closeDealWon");
    if (outcome === "lost") return t("approval.kind.closeDealLost");
  }
  const stage = approval.proposed_change?.to_stage_name;
  if (approval.kind === "deal_proposal_stage" && typeof stage === "string") {
    return t("approval.kind.dealProposalStageNamed", { stage });
  }
  return approvalKindLabel(approval.kind, t);
}

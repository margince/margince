// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";
import { problemCode, problemDetails, problemFieldErrors } from "./problembody";

// The provider checks of a chat account's credentials; each detail is English.
// Each code maps to its key under connectors.business.refused.
type BusinessRefusal<K> = K extends `connectors.business.refused.${infer Name}`
  ? Name
  : never;

const CHAT_CREDENTIAL_REFUSALS: Readonly<
  Record<string, BusinessRefusal<MessageKey>>
> = {
  whatsapp_token_rejected: "tokenRejected",
  whatsapp_app_secret_mismatch: "appSecretMismatch",
  whatsapp_permission_missing: "permissionMissing",
  whatsapp_account_not_readable: "accountNotReadable",
  whatsapp_number_not_in_account: "numberNotInAccount",
  whatsapp_subscription_unconfirmed: "subscriptionUnconfirmed",
  whatsapp_unreachable: "metaUnreachable",
  whatsapp_setup_refused: "metaRefused",
  whatsapp_two_step_pin_set: "twoStepPinSet",
  whatsapp_account_received_elsewhere: "accountReceivedElsewhere",
  whatsapp_account_taken_over: "accountTakenOver",
  whatsapp_echoes_off: "echoesOff",
  whatsapp_number_on_own_app: "numberOnOwnApp",
  whatsapp_number_entered_by_hand: "numberEnteredByHand",
  whatsapp_selection_changed: "selectionChanged",
  zalo_oa_mismatch: "zaloOAMismatch",
  zalo_grant_refused: "zaloGrantRefused",
  zalo_token_spent: "zaloTokenSpent",
  zalo_unreachable: "zaloUnreachable",
  zalo_setup_refused: "zaloRefused",
  zalo_check_needs_credentials: "zaloCheckNeedsCredentials",
  zalo_check_oa_mismatch: "zaloCheckOAMismatch",
  zalo_check_renewal_running: "zaloCheckRenewalRunning",
  zalo_check_not_renewed: "zaloCheckNotRenewed",
  zalo_check_oa_unread: "zaloCheckOAUnread",
  zalo_check_unsettled: "zaloCheckUnsettled",
};

function chatCredentialRefusalCopy(): [string, MessageKey][] {
  return Object.entries(CHAT_CREDENTIAL_REFUSALS).map(([code, name]) => [
    code,
    `connectors.business.refused.${name}`,
  ]);
}

type BusinessReplyRefusal = NonNullable<
  components["schemas"]["ActivityBusinessReply"]["refusal"]
>;

// A refused business reply names its reason in the code business_reply_<reason>,
// worded as the composer words a disabled Reply.
const BUSINESS_REPLY_REFUSAL_COPY: Readonly<
  Record<BusinessReplyRefusal, MessageKey>
> = {
  not_reader: "compose.businessReply.not_reader",
  needs_human: "compose.businessReply.needs_human",
  no_reply_right: "compose.businessReply.no_reply_right",
  window_closed: "compose.businessReply.window_closed",
  account_offline: "compose.businessReply.account_offline",
};

function businessReplyRefusalCopy(): [string, MessageKey][] {
  return Object.entries(BUSINESS_REPLY_REFUSAL_COPY).map(([reason, key]) => [
    `business_reply_${reason}`,
    key,
  ]);
}

// Wire codes whose server detail is not a sentence for this screen's reader,
// and the catalog copy problemDetail (problem.ts) shows in its place.
export const PROBLEM_CODE_COPY = new Map<string, MessageKey>([
  ["deal_contracts_cross_company", "deals.contractCompanyBlocked"],
  ["company_merge_contract_mismatch", "companies.contractMergeBlocked"],
  ["booking_horizon", "scheduling.windowHorizon"],
  ["booking_notice", "scheduling.windowNotice"],
  ["booking_limits", "scheduling.windowLimits"],
  ["length_not_offered", "book.lengthNotOffered"],
  ["approval_preview_incomplete", "approval.preview.incomplete"],
  ["approval_preview_unavailable", "approval.preview.unavailable"],
  ["approval_preview_conflict", "approval.preview.resolveConflict"],
  ["approval_needs_wider_sight", "approval.preview.needsWiderSight"],
  // An edit that moves an entity id; the detail names JSON paths.
  ["retargeted", "approval.editRetargeted"],
  // An Outlook data file the import refused, or a stored one that is gone.
  ["pst_not_a_pst", "backfill.pstError.notPst"],
  ["pst_ansi", "backfill.pstError.ansi"],
  ["pst_four_k_pages", "backfill.pstError.fourK"],
  ["pst_encrypted", "backfill.pstError.encrypted"],
  ["pst_damaged", "backfill.pstError.damaged"],
  ["pst_too_many_items", "backfill.pstError.tooMany"],
  ["file_missing", "backfill.pstError.missing"],
  ["folder_unknown", "backfill.pstError.folderUnknown"],
  ["gateway_unavailable", "common.gatewayUnavailable"],
  ["request_timed_out", "common.requestTimedOut"],
  ["assistant_unavailable", "common.assistantUnavailable"],
  ["team_rules_unavailable", "common.teamRulesUnavailable"],
  // No model is connected; the screens with a button for model work add the link.
  ["ai_not_configured", "connectAi.first"],
  ["ai_allowance_used_up", "common.aiAllowanceUsedUp"],
  ["provider_out_of_credit", "common.providerOutOfCredit"],
  ["provider_unauthorized", "common.providerUnauthorized"],
  ["provider_unavailable", "common.providerUnavailable"],
  ["calendar_unavailable", "scheduling.calendarUnavailable"],
  ["permission_denied", "common.permissionDenied"],
  // The record is visible but not the caller's to change; the detail is English.
  ["attach_authority", "common.attachAuthority"],
  ["consumer_mail_domain", "captureValue.consumerMail"],
  ["seat_tier_insufficient", "common.seatReadOnly"],
  ["trial_ended", "common.trialEnded"],
  ["license_lapsed", "common.licenseLapsed"],
  ["role_cannot_capture", "connectors.roleCannotCapture"],
  // The installation switched off individual performance; the detail is English.
  ["individual_performance_off", "common.individualPerformanceOff"],
  // An owner filter naming someone the reader may not measure; the detail is English.
  ["owner_not_measurable", "common.ownerNotMeasurable"],
  // The server's skew detail is English, worded for API and agent readers.
  ["version_skew", "common.versionSkew"],
  // The detail names a stage or a kind of stage in English.
  ["stage_not_in_pipeline", "deal.stageOtherPipeline"],
  ["pipeline_retired", "deal.pipelineRetired"],
  ["last_closing_stage", "stage.lastClosing"],
  // Every code httperr.Duplicate sends: its detail is one fixed API sentence
  // for all of them. backend/gates/frontendproblemcodecopy_test.go holds the set.
  ["duplicate_email", "common.duplicate.email"],
  ["duplicate_domain", "common.duplicate.domain"],
  ["duplicate_linkedin_url", "common.duplicate.linkedinUrl"],
  ["lead_holds_email", "common.duplicate.leadHolds"],
  ["contact_holds_email", "common.duplicate.contactHolds"],
  ["slot_taken", "common.duplicate.slotTaken"],
  ["import_source_busy", "import.sourceBusy"],
  ...chatCredentialRefusalCopy(),
  ...businessReplyRefusalCopy(),
  // The field refusal of a pasted Zalo file; the server's words are for API callers.
  ["zalo_verifier_unreadable", "addChannel.zalo.verifierUnreadable"],
  // The team chat link refusals: each detail is an English API sentence.
  ["channel_bot_not_connected", "channelLink.refused.botNotConnected"],
  ["channel_not_found", "channelLink.refused.channelNotFound"],
  ["channel_ambiguous", "channelLink.refused.channelAmbiguous"],
  ["channel_name_refused", "channelLink.refused.nameRefused"],
  ["channel_name_taken", "channelLink.refused.nameTaken"],
  ["channel_not_private", "channelLink.refused.channelNotPrivate"],
  ["channel_bot_not_member", "channelLink.refused.botNotMember"],
  ["channel_already_linked", "channelLink.refused.channelAlreadyLinked"],
  ["record_already_linked", "channelLink.refused.recordAlreadyLinked"],
  ["channel_provider_unreachable", "channelLink.refused.providerUnreachable"],
  // The messaging account refusals; each detail is an English sentence for operators.
  ["channel_connections_not_configured", "connectors.problem.notConfigured"],
  ["channel_credentials_not_configured", "connectors.problem.credentialStore"],
  ["channel_provider_rejected", "connectors.problem.providerRejected"],
  ["channel_retry_unavailable", "connectors.problem.retryUnavailable"],
  ["channel_token_rejected", "connectors.problem.tokenRejected"],
  ["channel_workspace_already_bound", "connectors.problem.botAlreadyConnected"],
  ["whatsapp_signup_expired", "connectors.problem.signupExpired"],
  [
    "zalo_domain_settings_not_configured",
    "connectors.problem.zaloDomainSettings",
  ],
  ["zalo_domain_file_unavailable", "connectors.problem.zaloDomainFile"],
  [
    "channel_conversation_already_chosen",
    "channelLink.refused.conversationAlreadyChosen",
  ],
  [
    "channel_conversations_unsupported",
    "channelLink.refused.conversationsUnsupported",
  ],
  ["channel_member_not_in_chat", "channelLink.refused.memberNotInChat"],
  [
    "channel_member_not_in_app_audience",
    "channelLink.refused.memberNotInAppAudience",
  ],
  ["channel_member_not_added", "channelLink.refused.memberNotAdded"],
  ["website_form_busy", "webForms.handlingBusy"],
  // The server's detail lists the closed vocabulary by its wire spellings.
  ["win_evidence_required", "deals.winEvidenceRequired"],
  // The detail is one English sentence per review state; legalReviewRefusalCopy
  // picks the state's own sentence when the fault names it.
  ["legal_review_required", "legalReview.advanceRefused"],
  ["run_in_flight", "import.reason.run_in_flight"],
  // A date-only meeting cannot hold its host's calendar hour.
  ["day_holds_host_slot", "activity.dayHoldsHostSlot"],
  // The member invite's refusals: the detail is English and names no screen.
  ["already_invited", "users.alreadyInvited"],
  ["email_taken", "users.emailTaken"],
  ["removed_member_email", "users.removedEmail"],
  // A legal entity's refusals: the detail is English and names no screen.
  ["legal_entity_has_members", "legalEntities.hasMembers"],
  ["legal_entity_is_assessed_against", "legalEntities.assessedAgainst"],
  ["legal_entity_name_taken", "legalEntities.nameTaken"],
  ["legal_entity_restore_name_taken", "legalEntities.restoreNameTaken"],
  ["invalid_iban", "legalEntities.invalidIban"],
  ["invalid_bic", "legalEntities.invalidBic"],
  ["invalid_country", "legalEntities.invalidCountry"],
  ["invalid_language", "legalEntities.invalidLanguage"],
  // The phone parser's details are English and speak of E.164.
  ["phone_empty", "common.phone.empty"],
  ["phone_needs_country_code", "common.phone.needsCountryCode"],
  ["phone_malformed", "common.phone.malformed"],
  // The detail speaks of a promotion; the screen calls it a qualification.
  ["contact_has_deal", "lead.demoteContactHasDeal"],
  // A contact's address, profile, country and date refusals: the detail names
  // wire keys and the request schema.
  ["email_names_no_one", "create.emailNamesNoOne"],
  ["address_erased", "create.addressErased"],
  ["linkedin_url_malformed", "create.linkedinMalformed"],
  ["linkedin_url_not_linkedin", "create.linkedinNotLinkedin"],
  ["linkedin_url_not_profile", "create.linkedinNotProfile"],
  ["invalid_date_range", "create.dateRangeReversed"],
  ["domain_malformed", "create.domainMalformed"],
  // params.name names the chosen parent, which already sits below the company.
  ["parent_company_below", "create.parentCompanyBelow"],
  ["parent_company_self", "create.parentCompanySelf"],
  // params.name names the colleague, since the field can hold several.
  ["colleague_may_not_edit_leads", "webForms.refused.leadRights"],
  ["colleague_not_active", "webForms.refused.notActive"],
  ["too_many_colleagues", "webForms.refused.tooMany"],
  ["delivery_team_gone", "delivery.teamGone"],
  ["invalid_country_code", "legalEntities.invalidCountry"],
  // A Deal Room refusal: the detail is an English API sentence.
  ["deal_room_document_already_present", "room.docs.alreadyPresent"],
  // The detail says to regenerate, which a draft cannot; one sentence serves both.
  ["offer_lapsed", "offer.lapsed"],
  // A name or membership clash a screen words as its own field's refusal.
  ["pipeline_name_taken", "pipeline.nameTaken"],
  ["pipeline_default_taken", "pipeline.defaultTaken"],
  ["stage_name_taken", "stage.nameTaken"],
  ["custom_field_label_taken", "cf.labelTaken"],
  ["already_on_list", "lists.alreadyOnShortlist"],
  // The currency rate refusals name wire fields and the server's digit limits.
  ["fx_rate_base_self", "settings.rates.fromIsBase"],
  ["fx_rate_currency", "settings.rates.fromNotCurrency"],
  ["fx_rate_positive", "settings.rates.rateNotPositive"],
  ["fx_rate_past", "settings.rates.pastDate"],
  // A target month a published sales goal plan owns; the detail is English.
  ["plan_owned", "reporting.targetPlanOwned"],
  // A member's own profile that is not a LinkedIn profile.
  ["linkedin_profile_url_invalid", "common.linkedinProfileInvalid"],
]);

// A refused custom interval, by the reason the server or the date fields
// name. A reason this build does not know reads as the general sentence.
const INTERVAL_REFUSAL_COPY: Readonly<Record<string, MessageKey>> = {
  interval_missing: "reporting.interval.missing",
  end_before_start: "reporting.interval.endBeforeStart",
  longer_than_a_year: "reporting.interval.tooLong",
  starts_after_cutoff: "reporting.interval.afterCutoff",
};

export function intervalRefusalCopy(reason: unknown): MessageKey {
  const known =
    typeof reason === "string" && Object.hasOwn(INTERVAL_REFUSAL_COPY, reason)
      ? INTERVAL_REFUSAL_COPY[reason]
      : undefined;
  return known ?? "reporting.interval.invalid";
}

export function reportingIntervalCopy(
  problem: unknown,
): MessageKey | undefined {
  if (problemCode(problem) !== "reporting_interval_invalid") return undefined;
  return intervalRefusalCopy(problemDetails(problem)?.reason);
}

// An archived record's refusal: the words ask for a restore only when the
// record's kind has one, which the server says in details.restorable.
export function archivedRecordCopy(problem: unknown): MessageKey | undefined {
  if (problemCode(problem) !== "record_archived") return undefined;
  return problemDetails(problem)?.restorable === true
    ? "common.recordArchived.restorable"
    : "common.recordArchived";
}

// The held refusal names no record; its words depend only on whether the
// colleague who holds the contact was asked to share it.
export function heldByColleagueCopy(problem: unknown): MessageKey | undefined {
  if (problemCode(problem) !== "contact_held_by_colleague") return undefined;
  return problemDetails(problem)?.share_requested === true
    ? "common.heldByColleague.asked"
    : "common.heldByColleague";
}

// The next step a legal refusal asks for, by the review state it names. An
// older server and the create refusal name none, and keep the generic sentence.
const LEGAL_REVIEW_STATE_COPY: Readonly<Record<string, MessageKey>> = {
  none: "legalReview.advanceRefused",
  pending: "legalReview.advanceRefused.pending",
  changes_needed: "legalReview.advanceRefused.changesNeeded",
  terms_changed: "legalReview.advanceRefused.termsChanged",
};

export function legalReviewRefusalCopy(
  problem: unknown,
): MessageKey | undefined {
  const fault = problemFieldErrors(problem).find(
    (f) => f.code === "legal_review_required",
  );
  const state = fault?.params?.review_state;
  return state !== undefined && Object.hasOwn(LEGAL_REVIEW_STATE_COPY, state)
    ? LEGAL_REVIEW_STATE_COPY[state]
    : undefined;
}

// The grant a capture refusal names; an older server sends none, and the
// sentence then names no grant.
const CAPTURE_REFUSAL_COPY: Readonly<Record<string, MessageKey>> = {
  activity: "connectors.roleCannotCapture.activity",
  contact: "connectors.roleCannotCapture.contact",
  lead: "connectors.roleCannotCapture.lead",
  seat: "connectors.roleCannotCapture.seat",
};

export function captureRefusalCopy(missing: unknown): MessageKey {
  const named =
    typeof missing === "string" && Object.hasOwn(CAPTURE_REFUSAL_COPY, missing)
      ? CAPTURE_REFUSAL_COPY[missing]
      : undefined;
  return named ?? "connectors.roleCannotCapture";
}

// A capture refusal names the grant the member lacks when the server says which.
export function roleCannotCaptureCopy(
  problem: unknown,
): MessageKey | undefined {
  if (problemCode(problem) !== "role_cannot_capture") return undefined;
  return captureRefusalCopy(problemDetails(problem)?.missing);
}

// Not in PROBLEM_CODE_COPY: other routes send too_large, unsupported_type and
// not_implemented with other meanings, so only the photo reading asks for these.
const CARD_PHOTO_REFUSAL_COPY: Readonly<Record<string, MessageKey>> = {
  unsupported_type: "vcardImport.photoRefused.unsupportedType",
  too_large: "vcardImport.photoRefused.tooLarge",
  body_too_large: "vcardImport.photoRefused.tooLarge",
  not_readable: "vcardImport.photoRefused.notReadable",
  format_not_carried: "vcardImport.photoRefused.formatNotCarried",
  model_reads_no_photos: "vcardImport.photoRefused.noModel",
  too_many_cards: "vcardImport.photoRefused.tooManyCards",
  no_cards: "vcardImport.photoRefused.noCards",
  not_implemented: "vcardImport.photoRefused.noModel",
};

// A card photo's refusal names its reason on the `file` fault, or in the code of
// a refusal that names no field.
export function cardPhotoRefusalCopy(problem: unknown): MessageKey | undefined {
  const code =
    problemFieldErrors(problem).find((fault) => fault.field === "file")?.code ??
    problemCode(problem) ??
    "";
  return Object.hasOwn(CARD_PHOTO_REFUSAL_COPY, code)
    ? CARD_PHOTO_REFUSAL_COPY[code]
    : undefined;
}

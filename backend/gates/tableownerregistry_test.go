// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gates

// WHICH module owns each table's writes — the registry alone.
//
// Apart from the walk that enforces it (tableownership_test.go) because it is
// data rather than logic: 400-odd lines a reader consults one line of, in front
// of a gate a reader reads whole. The two are one gate; only the file is split.

// tableOwners maps every core-migration table to the ONE module whose store
// owns its writes. docs/reference/entity-model/ is rendered from it, and a
// module's doc.go points there rather than copying it. This map is the hand-maintained artifact: a new table gets an owner here
// before its first write lands.
// gatekit:fixture the owning module path each table's writes are compared
// against — expected data, not a cost anyone is paying.
var tableOwners = map[string]string{
	"report_projection_fence":        storekitOwned,
	"reporting_framework":            "internal/modules/reporting",
	"reporting_framework_revision":   "internal/modules/reporting",
	"report_definition":              "internal/modules/reporting",
	"report_definition_revision":     "internal/modules/reporting",
	"sales_target":                   "internal/modules/reporting",
	"sales_target_revision":          "internal/modules/reporting",
	"sales_goal_plan":                "internal/modules/reporting",
	"sales_goal_plan_revision":       "internal/modules/reporting",
	"report_schedule":                "internal/modules/reporting",
	"report_execution":               "internal/modules/reporting",
	"report_edition":                 "internal/modules/reporting",
	"report_edition_contribution":    "internal/modules/reporting",
	"report_edition_question":        "internal/modules/reporting",
	"report_edition_question_source": "internal/modules/reporting",
	// identity
	"app_user":            "internal/modules/identity",
	"team":                "internal/modules/identity",
	"team_membership":     "internal/modules/identity",
	"session":             "internal/modules/identity",
	"passport":            "internal/modules/identity",
	"setup_token":         "internal/modules/identity",
	"auth_token":          "internal/modules/identity",
	"role":                "internal/modules/identity",
	"role_assignment":     "internal/modules/identity",
	"federated_identity":  "internal/modules/identity",
	"user_mfa":            "internal/modules/identity",
	"mfa_recovery_code":   "internal/modules/identity",
	"mfa_challenge_spent": "internal/modules/identity",
	// The columns a role reads as withheld; written by administration, read
	// by the grant loader into the principal.
	"field_mask":               "internal/modules/identity",
	"maskable_field":           "internal/modules/identity",
	"record_grant":             "internal/modules/identity",
	"oauth_client":             "internal/modules/identity",
	"oauth_authorization_code": "internal/modules/identity",
	"oauth_grant":              "internal/modules/identity",
	"oauth_refresh_token":      "internal/modules/identity",
	"onboarding_wizard_state":  "internal/modules/identity",
	// contacts
	"contact":        "internal/modules/contacts",
	"contact_email":  "internal/modules/contacts",
	"contact_social": "internal/modules/contacts",
	"contact_phone":  "internal/modules/contacts",
	// The channel identity is a resolution key on the contact, not connection
	// state: it answers "which Contact is this Telegram user", so it lives with
	// the one dedupe implementation that resolves them.
	"contact_channel_identity": "internal/modules/contacts",
	// What was promised, asked and decided in captured conversations
	// (ADR-0097 D1). It lives with contacts because a claim is an attribute of
	// the CONTACT it is about, written through the same store that owns them.
	"conversation_claim":        "internal/modules/contacts",
	"company":                   "internal/modules/contacts",
	"company_domain":            "internal/modules/contacts",
	"company_offered_value":     "internal/modules/contacts",
	"company_relationship_type": "internal/modules/contacts",
	"signal_thread_scan":        "internal/compose",
	// One reader's frozen walk through their worklist. Owned by the compose
	// package that writes it, the way compose/weekly owns team_weekly_review.
	"worklist_snapshot": "internal/compose/worklistsnap",
	// Home no longer keeps answers and nothing in this binary uses these four
	// tables. They stay for the previous binary during a rolling deploy
	// (docs/how-to/apply-migrations.md), and their fence triggers still run.
	// A later release drops the tables, the triggers and these entries.
	"home_layout":             "internal/compose",
	"mail_choice":             "internal/compose",
	"home_read_cache":         "internal/compose",
	"home_read_fence":         "internal/compose",
	"home_read_forgotten":     "internal/compose",
	"home_read_fence_pending": "internal/compose",
	"relationship":            "internal/modules/contacts",
	"partner":                 "internal/modules/contacts",
	"lead":                    "internal/modules/contacts",
	"lead_score_history":      "internal/modules/contacts",
	"lead_manual_signal":      "internal/modules/contacts",
	"lead_origin":             "internal/modules/contacts",
	"lead_disqualify_reason":  "internal/modules/contacts",
	"partner_stage":           "internal/modules/contacts",
	// A prospect passed from an SDR to an account executive: the row carrying
	// its current state, the append-only transitions behind it, and the
	// administered reason a refusal names. contacts owns them because the SUBJECT
	// is a lead or a contact; the deal an acceptance produces is an outcome, and
	// compose wires the caller that does both.
	"sdr_handoff":         "internal/modules/contacts",
	"sdr_handoff_event":   "internal/modules/contacts",
	"sdr_handoff_reason":  "internal/modules/contacts",
	"legal_entity":        "internal/modules/contacts",
	"legal_entity_member": "internal/modules/contacts",
	"company_vat_check":   "internal/modules/contacts",
	// The evidence of a company or contact: field_provenance rows with a value,
	// and the older rows that wait in the legacy tables to move. storekit writes
	// the stamps, the rows without a value, and this gate does not walk it.
	"field_provenance":             "internal/modules/contacts",
	"company_fact_legacy":          "internal/modules/contacts",
	"company_profile_field_legacy": "internal/modules/contacts",
	"contact_profile_field_legacy": "internal/modules/contacts",
	// The signature pass's per-contact read cursor (PO-F-2a): which mail was
	// already shown to the model, so the same empty signature is not re-read
	// every night.
	"contact_signature_enrich_state": "internal/modules/contacts",
	"company_fact_revision":          "internal/modules/contacts",
	"company_geocode_state":          "internal/modules/contacts",
	"geocode_cache":                  "internal/modules/contacts",
	"geocode_country_cache":          "internal/modules/contacts",
	"company_address_country":        "internal/modules/contacts",
	"contact_address_country":        "internal/modules/contacts",
	// What a technical lookup last read for one company, per public source,
	// and what those sources answered. The cache is installation-global for
	// the same reason geocode_cache is — a domain's DNS records are the same
	// for every tenant — and contacts owns both because it owns the company
	// record they describe.
	"company_technical_state": "internal/modules/contacts",
	"technical_lookup_cache":  "internal/modules/contacts",
	// What a mail domain is allowed to create. It governs COMPANY
	// creation, which contacts owns, so the verdict lives with the records it
	// authorizes rather than with the capture path that asks the question.
	"company_domain_disposition": "internal/modules/contacts",
	"site_read":                  "internal/modules/contacts",
	"site_read_proposal":         "internal/modules/contacts",
	// DH-DDL-1: the pair verdicts live with the ONE dedupe implementation.
	"dedupe_candidate":  "internal/modules/contacts",
	"dedupe_scan_state": "internal/modules/contacts",
	// deals (incl. the E03 offer engine: rate-card + versioned offers)
	"commission_entry":          "internal/modules/commissions",
	"contract":                  "internal/modules/contracts",
	"deal":                      "internal/modules/deals",
	"pipeline":                  "internal/modules/deals",
	"stage":                     "internal/modules/deals",
	"stage_exit_criterion":      "internal/modules/deals",
	"deal_stage_evidence":       "internal/modules/deals",
	"deal_stage_history":        "internal/modules/deals",
	"deal_acquisition_source":   "internal/modules/deals",
	"deal_loss_reason":          "internal/modules/deals",
	"deal_loss_reason_mapping":  "internal/modules/deals",
	"record_assignment":         "internal/modules/assignments",
	"record_role":               "internal/modules/assignments",
	"project_health_assessment": "internal/modules/projects",
	// The Deal Room is its own capability rather than a corner of deals: it
	// owns an external audience, its own credentials and an immutable
	// publication history, none of which the deal spine has a place for.
	"deal_room":             "internal/modules/dealrooms",
	"deal_room_participant": "internal/modules/dealrooms",
	"deal_room_invitation":  "internal/modules/dealrooms",
	"deal_room_session":     "internal/modules/dealrooms",
	"deal_room_document":    "internal/modules/dealrooms",
	"deal_room_thread":      "internal/modules/dealrooms",
	"deal_room_comment":     "internal/modules/dealrooms",
	"deal_room_engagement":  "internal/modules/dealrooms",
	// The nightly close-date pass and the eligible set it froze at the start of
	// one. Deals-owned rather than folded into assurance's run tables: a module
	// never writes a sibling's, and the two sweeps answer to different rules.
	"close_date_run":        "internal/modules/deals",
	"close_date_run_member": "internal/modules/deals",
	// One machine correction's lifecycle: what it changed, and whether somebody
	// has since taken it back. NOT a second audit ledger — the audit row owns
	// the before/after images and this row points at it.
	"deal_correction": "internal/modules/deals",
	// The day's first risk pass and the deals it judged material and at risk.
	// Written by compose's hourly pass through deals.RecordRiskDay; the day is
	// aged out by the retention engine and its verdicts go with it.
	"deal_risk_day":     "internal/modules/deals",
	"deal_risk_verdict": "internal/modules/deals",
	// Deal Scout's suggestions and the evidence each cites. Written by
	// compose's hourly deal_scout pass through deals.RecordSuggestionTx, and
	// decided by a rep through the deals store.
	"deal_suggestion":          "internal/modules/deals",
	"legal_review":             "internal/modules/deals",
	"tag_suggestion":           "internal/modules/collections",
	"tag_suggestion_evidence":  "internal/modules/collections",
	"tag_interest_read":        "internal/modules/collections",
	"deal_suggestion_evidence": "internal/modules/deals",
	// The project is its own bounded context, superseding ADR-0073 — see
	// modules/projects/doc.go. This entry is what makes that a rule rather than
	// a layout: a statement writing either table from any other package fails
	// TestEveryPackageOnlyWritesTablesItOwns.
	"project":                    "internal/modules/projects",
	"project_phase_history":      "internal/modules/projects",
	"fx_rate":                    "internal/modules/deals",
	"product":                    "internal/modules/deals",
	"tax_rate":                   "internal/modules/deals",
	"product_translation":        "internal/modules/deals",
	"offer":                      "internal/modules/deals",
	"offer_line_item":            "internal/modules/deals",
	"deal_product":               "internal/modules/deals",
	"deal_line_item":             "internal/modules/deals",
	"sales_initiative":           "internal/modules/initiatives",
	"sales_initiative_revision":  "internal/modules/initiatives",
	"sales_initiative_member":    "internal/modules/initiatives",
	"sales_initiative_baseline":  "internal/modules/initiatives",
	"sales_initiative_enrolment": "internal/modules/initiatives",
	"offer_template":             "internal/modules/deals",
	// activities
	"activity":                 "internal/modules/activities",
	"transcript_read":          "internal/modules/activities",
	"transcript_read_proposal": "internal/modules/activities",
	"attachment_extraction":    "internal/modules/activities",
	"activity_link":            "internal/modules/activities",
	// The evidence that qualified an activity for the statutory retention
	// floor (A165/ADR-0114). It hangs off `activity` and is written by the
	// stamp, so it belongs to the module that owns the row it substantiates.
	"activity_retention_evidence": "internal/modules/activities",
	// How a reply verdict came to be what it is: the classifier's own judgement
	// and every human correction after it. It hangs off `activity` and is
	// written beside the column it explains, so it belongs to the module that
	// owns that row.
	"activity_reply_verdict_history": "internal/modules/activities",
	// Whether our own reply settled the request an inbound message made. It
	// hangs off `activity` and is written beside the owed verdict it completes,
	// so it belongs to the module that owns that row — the same ground the
	// reply-verdict history above stands on.
	"activity_request_settlement":   "internal/modules/activities",
	"activity_reminder_delivery":    "internal/modules/activities",
	"activity_commitment_admission": "internal/modules/activities",
	// Which owed mails had their stored original re-read for a calendar method.
	// Its candidates are owedSQL, which this module owns, so the marker is here
	// rather than beside the compose-owned markers of the meeting passes.
	"activity_calendar_method_backfill": "internal/modules/activities",
	// The external identities one message answers to — its RFC Message-ID, its
	// calendar occurrence. It hangs off `activity` and decides which row a
	// second provider's copy of a message resolves to, so it belongs to the
	// module that owns that row.
	"activity_identity":        "internal/modules/activities",
	"activity_mail_reference":  "internal/modules/activities",
	"activity_sales_state":     "internal/modules/activities",
	"activity_link_suggestion": "internal/modules/activities",
	"activity_mail_assessment": "internal/modules/activities",
	"activity_reader_state":    "internal/modules/activities",
	"activity_review_template": "internal/modules/activities",
	"activity_review_response": "internal/modules/activities",
	"worklist_pin":             "internal/modules/activities",
	"worklist_done":            "internal/modules/activities",
	"meeting_readiness":        "internal/modules/activities",
	// ACT-DDL-3: who was in the interaction. It belongs beside activity and
	// activity_link for the same reason they belong together — it is part of
	// what an activity IS, not a graph artifact derived from one.
	"activity_participant": "internal/modules/activities",
	// What a meeting BECAME and when. It hangs off activity.meeting_status and
	// is written in the same transaction by the two doors that set it, so it
	// belongs to the module that owns the column it is the history of.
	"activity_meeting_history": "internal/modules/activities",
	// The named readers of an activity whose audience a human limited to
	// `selected`; it is written by the audience endpoint in the same
	// transaction as the column it qualifies.
	"activity_audience_member": "internal/modules/activities",
	// CG-DDL-1: the interaction projection. Owned by search per the ratified
	// module answer (ADR-0078 §2) — the graph capability lives inside the
	// search module, and a sibling would have to import its traversal
	// primitives, which a module may not do.
	"graph_interaction_edge": "internal/modules/search",
	"graph_contact_edge":     "internal/modules/search",
	// CG-DDL-2: LinkedIn ghosts. Owned by contacts because the work they exist
	// for is identity matching — the same dedupe rules, the same chokepoint.
	"email_signature":     "internal/modules/contacts",
	"linkedin_account":    "internal/modules/contacts",
	"linkedin_connection": "internal/modules/contacts",
	"attachment":          "internal/modules/activities",
	// The intent ledger: a key is provisional from before its bytes are stored until
	// the row that speaks for them commits. Five modules put bytes and each clears
	// its own key on the transaction writing its owning row, so the writes reach this
	// table from all of them through platform's helper — which is why the helper, and
	// the table with it, sit below every module rather than inside one.
	"stored_object_intent":     "internal/platform/storedobjects",
	"data_task_review":         "internal/platform/datatask",
	"data_task_run":            "internal/platform/datatask",
	"deal_document_hide":       "internal/modules/activities",
	"meeting_proposal":         "internal/modules/activities",
	"meeting_invitation":       "internal/modules/activities",
	"meeting_calendar_episode": "internal/modules/activities",
	"booking_page":             "internal/modules/activities",
	"booking_alias":            "internal/modules/activities",
	// approvals. The autonomy policy is what each rep decided about a KIND of
	// proposal, so it sits with the kinds and the decisions it counts.
	"approval":                 "internal/modules/approvals",
	"approval_autonomy_policy": "internal/modules/approvals",
	"approval_preference":      "internal/modules/approvals",
	// consent (the DSR case queue and the retention-policy catalog are
	// consent's; the engines that EXECUTE them live in privacy)
	"consent_purpose":   "internal/modules/consent",
	"contact_consent":   "internal/modules/consent",
	"consent_event":     "internal/modules/consent",
	"consent_doi_token": "internal/modules/consent",
	// What made business correspondence lawful, and the §7(3) flag: both are
	// the gate's own evidence (ADR-0098 D2/D4), written where the gate that
	// relies on them lives.
	"contact_acquisition_evidence":     "internal/modules/contacts",
	"privacy_notice_case":              "internal/modules/consent",
	"lead_privacy_notice":              "internal/modules/consent",
	"consent_text_version":             "internal/modules/consent",
	"communication_decision":           "internal/modules/consent",
	"communication_basis":              "internal/modules/consent",
	"lawful_basis_confirmation":        "internal/modules/consent",
	"communication_review":             "internal/modules/consent",
	"communication_instruction":        "internal/modules/consent",
	"communication_override":           "internal/modules/consent",
	"communication_suppression":        "internal/modules/consent",
	"existing_customer_notice":         "internal/modules/consent",
	"existing_customer_notice_purpose": "internal/modules/consent",
	"consent_qualifying_event":         "internal/modules/consent",
	"data_subject_request":             "internal/modules/consent",
	"privacy_request_proof":            "internal/modules/consent",
	"preference_token":                 "internal/modules/consent",
	// The emailed link that shows a contact their own record and carries their
	// marketing answer back, and what comes back through it. Consent's, because
	// what the token authorises is a consent decision and the address it was
	// delivered to is the evidence that decision rests on.
	"confirm_token":              "internal/modules/consent",
	"withdrawal_credential":      "internal/modules/consent",
	"contact_confirm_submission": "internal/modules/consent",
	// retention_policy sits in consent's DDL block (DM-DDL-10) but is OWNED by
	// privacy, because ownership here names the module whose store owns the
	// writes: privacy runs the nightly evaluator that reads it and, since the
	// authoring surface landed (GCS-WIRE-1..4), holds the only CRUD path to it.
	// Consent's bootstrap seed is the waiver below, not the owner — a boot-time
	// INSERT of the shipped defaults is not a store.
	"retention_policy": "internal/modules/privacy",
	// capture
	"raw_capture":                      "internal/modules/capture",
	"capture_connection":               "internal/modules/capture",
	"capture_sync_state":               "internal/modules/capture",
	"capture_backfill":                 "internal/modules/capture",
	"capture_backfill_creation":        "internal/modules/capture",
	"workspace_email_domain":           "internal/modules/capture",
	"capture_sender_override":          "internal/modules/capture",
	"capture_hide_rule":                "internal/modules/capture",
	"capture_chat_notice":              "internal/modules/capture",
	"capture_exclusion":                "internal/modules/capture",
	"capture_owner_identity":           "internal/modules/capture",
	"capture_alias_sighting":           "internal/modules/capture",
	"capture_alias_refused":            "internal/modules/capture",
	"capture_owner_identity_withdrawn": "internal/modules/capture",
	"capture_party_source_replay":      "internal/modules/capture",
	"capture_party_source":             "internal/modules/capture",
	"capture_import":                   "internal/modules/capture",
	"capture_thread_verdict":           "internal/modules/capture",
	"capture_counterparty_hold":        "internal/modules/capture",
	"capture_auto_enrich_state":        "internal/modules/capture",
	"capture_pending_counterparty":     "internal/modules/capture",
	"capture_auto_enrich_budget":       "internal/modules/capture",
	// What the QC-only test_mailbox connector has sent and whether its own
	// Sync has echoed it back yet — internal bookkeeping, not audited;
	// rows are retained rather than swept.
	"capture_test_mailbox_sent": "internal/modules/capture",
	// One receipt per repair pass per workspace turn — bookkeeping about a
	// pass rather than a record fact, not audited; pruned to a history.
	"capture_sweep_run": "internal/modules/capture",
	// What the pipeline decided about each message, for 24 hours. Written by
	// the sink alone; compose reads it and sweeps it, and the verdict engine
	// writes nothing here — its answers live in the disposition ledger and are
	// joined at read time.
	"capture_trace": "internal/modules/capture",
	// The workspace's own additions to and carve-outs from the shipped
	// consumer-mail baseline (CAP-PARAM-5).
	"capture_freemail_domain": "internal/modules/capture",
	// The workspace's bot channel: credentials, webhook secret and connection
	// status. It is a connection, so it sits with capture_connection under the
	// ONE connector.Sink rather than with the identities it delivers.
	"channel_connection": "internal/modules/capture",
	// A deal's or project's chat channel, and the ledger of what was posted
	// there.
	"chat_service":           "internal/modules/chatlinks",
	"chat_member_grant":      "internal/modules/chatlinks",
	"chat_team_installation": "internal/modules/chatlinks",
	"chat_channel_watch":     "internal/modules/chatlinks",
	"chat_team_thread":       "internal/modules/chatlinks",
	"chat_bot_delivery":      "internal/modules/chatlinks",
	"chat_root":              "internal/modules/chatlinks",
	"chat_send_attempt":      "internal/modules/chatlinks",
	"chat_member_room":       "internal/modules/chatlinks",
	"chat_link":              "internal/modules/chatlinks",
	"chat_post_item":         "internal/modules/chatlinks",
	// The installation-settings table (ADR-0090/A135). Owned by the platform
	// mechanism rather than by any module, which is the point: a setting's
	// MEANING belongs to the module that declares its entry, but no module
	// owns the row shape — platform/settings is the one writer, and a module
	// reaching this table directly would be re-implementing the governance
	// (validator, freeze probe, per-entry audit verb) the entry already
	// carries. The unusual owner is therefore the invariant, not an exception.
	"setting": "internal/platform/settings",
	// The extension tier's secret namespace (ADR-0120): the mapping from an
	// extension's own key names onto keyvault refs. Owned by the platform
	// mechanism for the same reason `setting` is — no module owns the row
	// shape, and a second writer would be a second namespace wall, which is
	// the one thing this table exists to be. platform/extsecrets is
	// therefore a walked root below, so the ownership really is enforced.
	"extension_secret": "internal/platform/extsecrets",
	// search
	"embedding":           "internal/modules/search",
	"embed_store_binding": "internal/modules/search",
	// ai (voice DNA: the derived profile artifact + corpus manifest;
	// the tracing spine: per-call metadata + opt-in captured payload)
	"ai_usage":               "internal/modules/ai",
	"voice_profile":          "internal/modules/ai",
	"voice_corpus_source":    "internal/modules/ai",
	"voice_build":            "internal/modules/ai",
	"voice_profile_version":  "internal/modules/ai",
	"voice_profile_delta":    "internal/modules/ai",
	"voice_learning_signal":  "internal/modules/ai",
	"ai_call":                "internal/modules/ai",
	"ai_call_payload":        "internal/modules/ai",
	"home_review_validation": "internal/modules/ai",
	"home_review_spend":      "internal/modules/ai",
	"ai_call_config":         "internal/modules/ai",
	"ai_feedback":            "internal/modules/ai",
	"ai_model_rate":          "internal/modules/ai",
	// agents (incl. the runner subpackage)
	"agent_run":  "internal/modules/agents",
	"runner_job": "internal/modules/agents",
	// Whether a rep granted an agent standing authority, and which of THEIR
	// OWN passports carries it. The grant records the decision; the passport
	// it names is minted by identity, which is the only writer of that table.
	"agent_standing_grant": "internal/modules/agents",
	// The AI-activity projection. Derived read-model state written by exactly
	// one consumer, so it carries no audit or outbox row of its own — the
	// events that FEED it carry the write shape at their own writers.
	"ai_task_instruction":      "internal/modules/ai",
	"ai_workspace_instruction": "internal/modules/ai",
	"ai_task_run":              "internal/modules/aiactivity",
	// automation (the deterministic trigger-and-action catalog)
	"workflow_run":            "internal/modules/automation",
	"notice":                  "internal/modules/notices",
	"notification_digest_run": "internal/modules/notices",
	"notification_preference": "internal/modules/notices",
	"intro_request":           "internal/modules/introductions",
	"automation_effect_claim": "internal/modules/automation",
	"automation":              "internal/modules/automation",
	// signals (the warm-room signal spine + its append-only resolution log)
	"finance_connection":         "internal/modules/finance",
	"provider_connection":        "internal/modules/integrations",
	"provider_connection_budget": "internal/modules/integrations",
	"provider_run":               "internal/modules/integrations",
	"provider_run_reservation":   "internal/modules/integrations",
	"provider_run_category":      "internal/modules/integrations",
	// The purchased VALUES, owned by contacts rather than by integrations
	// (migration 0219 says so in the DDL): the domain decides what a claim
	// means and how it renders, while integrations owns the run that bought
	// it. That split is what lets a contact page show a bought email beside a
	// canonical one and say which is which.
	"provider_employment_resolution": "internal/modules/contacts",
	"provider_applied_field":         "internal/modules/contacts",
	"contact_provider_claim":         "internal/modules/contacts",
	"relationship_nudge_dismissal":   "internal/modules/contacts",
	"finance_external_customer":      "internal/modules/finance",
	"finance_customer_link":          "internal/modules/finance",
	"finance_invoice":                "internal/modules/finance",
	"finance_payment":                "internal/modules/finance",
	"signal":                         "internal/modules/signals",
	"signal_resolution":              "internal/modules/signals",
	// collections
	"list":              "internal/modules/collections",
	"list_member":       "internal/modules/collections",
	"list_member_event": "internal/modules/collections",
	"list_revision":     "internal/modules/collections",
	"list_live_member":  "internal/modules/collections",
	"list_evaluation":   "internal/modules/collections",
	"list_visit":        "internal/modules/collections",
	"tag":               "internal/modules/collections",
	"taggable":          "internal/modules/collections",
	"saved_view":        "internal/modules/collections",
	// privacy (the erasure suppression list is the module's own state;
	// its other writes are ratified waivers below)
	"erasure_suppression": "internal/modules/privacy",
	"restore_drill":       "internal/modules/continuity",
	// customfields (the governed add-field engine's catalog)
	"custom_field": "internal/modules/customfields",
	// knowledge (the asked document corpus; the chunk is a derived artifact of
	// its document and carries no audit identity of its own)
	"knowledge_corpus":     "internal/modules/knowledge",
	"knowledge_document":   "internal/modules/knowledge",
	"knowledge_chunk":      "internal/modules/knowledge",
	"webhook_subscription": "internal/modules/webhooks",
	"webhook_delivery":     "internal/modules/webhooks",
	// webforms (the website form; a submission lands as a lead and its
	// timeline note, which contacts and activities own)
	"web_form":           "internal/modules/webforms",
	"web_form_last_post": "internal/modules/webforms",
	// comms (outbound delivery machinery; the activity row is the
	// user-visible fact and stays owned by activities)
	"comms_outbound": "internal/modules/comms",
	"scheduled_send": "internal/modules/activities",
	// the rep's unsent message: composer state beside the scheduled send, and
	// like it never an activity
	"mail_draft": "internal/modules/activities",
	// migration (the shared importer engine's run records, IEM-DDL-1;
	// native rows land through injected Writers, so the record tables'
	// owners are untouched)
	"import_run":        "internal/modules/migration",
	"import_record_map": "internal/modules/migration",
	// compose (HTTP replay protection is transport plumbing, not domain;
	// the brief read model is the cross-module ranker's own snapshot —
	// deals + contacts strength + activities compose only here)
	// The core's own count of what its ingress grammar refused, per unit per
	// class per day. compose owns it because the refusal happens at the
	// extension port, before any module is reached.
	"extension_ingest_refusal": "internal/compose",
	// Where a unit's bulk load stopped, written by the extension port.
	"extension_ingest_position": "internal/compose/extingress",
	// The running count and size of each unit's stored objects, kept by the
	// object capability beside the store call it counts.
	"extension_object_usage": "internal/compose/extcapability",
	"idempotency_key":        "internal/compose",
	// A bulk change and the user's confirmation of one. compose owns both
	// because the change spans three record types in two modules, and the
	// engine that writes them is the composition layer's (bulkchange.go).
	"bulk_operation":    "internal/compose",
	"bulk_confirmation": "internal/compose",
	// The MCP Tasks handle, beside the claim above and owned for the same
	// reason: it is transport-owned operational state, not a domain record, and
	// modules/agents declares the seam while owning no SQL.
	"agent_task": "internal/compose",
	// The activity-kind and channel-provider registries (DESIGN-SP4 §4):
	// derived from the composed connector/extension set at boot, so no domain
	// module decides "which providers exist" — compose observes it, the same
	// way it owns idempotency_key and agent_task.
	"activity_kind":    "internal/compose",
	"channel_provider": "internal/compose",
	"language":         "internal/compose/languages",
	"analytics_share":  "internal/compose",
	"report_run":       "internal/compose",
	"brief_run":        "internal/compose/briefs",
	"brief_item":       "internal/compose/briefs",
	// The weekly retrospective, in its own aggregate rather than the brief's:
	// a weekly row on brief_run would become "the latest brief" to the reader
	// that decides the next morning's overnight window, and weekly content on
	// brief_item would be cascaded away by deleting a deal.
	"weekly_review":                  "internal/compose/weekly",
	"team_weekly_review":             "internal/compose/weekly",
	"team_weekly_review_coverage":    "internal/compose/weekly",
	"team_weekly_review_member":      "internal/compose/weekly",
	"team_weekly_review_outlook":     "internal/compose/weekly",
	"team_weekly_review_rep":         "internal/compose/weekly",
	"team_weekly_review_rep_funnel":  "internal/compose/weekly",
	"team_weekly_review_rep_pattern": "internal/compose/weekly",
	"assurance_run_finding":          "internal/modules/assurance",
	"assurance_deal_receipt":         "internal/modules/assurance",
	"assurance_input_change":         "internal/modules/assurance",
	"assurance_run":                  "internal/modules/assurance",
	"assurance_source_coverage":      "internal/modules/assurance",
	// One pass of assurance over a scope, and what each finding contributed to
	// that pass's task. They belong to assurance because a cycle is a window
	// over its own findings; the TASK is an ordinary activity the caller mints
	// through the activities door, so no activity write lives here.
	"assurance_cycle":                 "internal/modules/assurance",
	"assurance_task_item":             "internal/modules/assurance",
	"assurance_exception":             "internal/modules/assurance",
	"assurance_resolution":            "internal/modules/assurance",
	"forecast_call":                   "internal/modules/forecasting",
	"forecast_capture_status":         "internal/modules/forecasting",
	"forecast_snapshot":               "internal/modules/forecasting",
	"forecast_contribution":           "internal/modules/forecasting",
	"record_link":                     "internal/modules/recordlinks",
	"weekly_plan":                     "internal/modules/weeklyplan",
	"weekly_plan_commitment":          "internal/modules/weeklyplan",
	"weekly_review_deal":              "internal/compose/weekly",
	"weekly_review_outlook":           "internal/compose/weekly",
	"weekly_review_driver":            "internal/compose/weekly",
	"weekly_review_scorecard":         "internal/compose/weekly",
	"weekly_review_learning":          "internal/compose/weekly",
	"weekly_review_learning_citation": "internal/compose/weekly",
	// The company view's per-user visit baseline: view state, not a record
	// fact, so it is written without an audit row — the saved-view ruling.
	// The contact view acknowledges visits into the SAME table (one baseline
	// per user per record, whatever kind of record it is), ratified below.
	"user_record_view": "internal/compose/company360",
	// Which activities have had their stored originals re-read for further
	// participants. Job bookkeeping about a background pass rather than a
	// fact about a customer, and the pass is composed here because it spans
	// the mail and calendar parsers that no single module may reach across.
	"activity_participant_replay": "internal/compose",
	// Which captured meetings have had their attendees resolved under the
	// current rule — the same kind of bookkeeping as the replay marker above,
	// owned here for the same reason. A marker of its own because the replay's
	// records a completed PARSE, and every meeting this pass must re-read
	// already carries one.
	"activity_meeting_attendee_repair": "internal/compose",
	// Which captured meetings have had their stored original re-read for the
	// RSVP nobody looked at when they were captured. The same bookkeeping,
	// owned here for the same reason — and a marker of its own again, because
	// this one records a completed JUDGEMENT about whether the meeting is off,
	// which neither marker above answers.
	"activity_meeting_rsvp_backfill": "internal/compose",
	// Which received emails have been re-read for whether the seat wrote them
	// from another address of theirs. The same bookkeeping, owned here for the
	// same reason.
	"activity_own_sent_mail_repair": "internal/compose",
	// The one-row bound on that pass: mail captured before its migration ran.
	"activity_own_sent_mail_repair_cutoff": "internal/compose",
	// The rep's own "not this, not now" on a suggestion: per user, keyed on
	// the evidence it fired on. Same ruling — view state, no audit row.
	"suggestion_dismissal": "internal/compose/company360",
	// The account scan's per-user row: the last findings the model read for
	// this reader, and the job carrier of the read in flight. Same ruling.
	"company_scan":        "internal/compose/companyscan",
	"deal_move_dismissal": "internal/compose/dealstatus",
	// The reader's own "not this, not now" on the page's one moment, held
	// against the evidence it fired on so it re-arms when that evidence moves
	// (ADR-0096 D3). View state: no audit row, no outbox event, no other
	// viewer's page.
	"contact_moment_dismissal": "internal/compose/contact360",
	// platform, the key vault: the local provider's ciphertext store. No
	// workspace_id — a deployment credential belongs to the installation, not a
	// tenant.
	"vault_secret": keyVaultStoreDir,
	// The refs waiting for the vault to confirm their delete, queued in the
	// transaction that stops naming each one. Same package, same posture.
	"vault_secret_retired": keyVaultStoreDir,

	// River's own queue table. Owned by the package that runs the fleet, which
	// is the only one that writes it directly: the client library writes the
	// rest, and a purge is the one statement this tree issues against it.
	"river_job": jobsStoreDir,

	// platform, storekit: the audit+outbox pair has one sanctioned writer.
	// system_log is the non-entity operational ledger written through
	// storekit.LogSystem, the same storekit-owned posture as audit_log.
	"audit_log":    storekitOwned,
	"event_outbox": storekitOwned,
	"system_log":   storekitOwned,
	// The bookkeeping rows of the background passes. A module reaches its row
	// through the storekit readers and writers, with a shape of its own.
	"installation_state": storekitOwned,
	// One reader's generated summaries of a company, a contact or a deal:
	// derived content, rebuilt from the record, read by no other reader.
	"generated_summary": generatedSummaryStoreDir,
	// Each record's status line, shared by its readers and served only to one
	// who may open every activity it was written from.
	"standing_line": generatedSummaryStoreDir,
	// Why a task is on one reader's list, rebuilt from the task's records.
	"task_explanation": generatedSummaryStoreDir,
	// Retained for the language data task and for erasure of sentences from
	// older workers during a rolling upgrade. Home never serves these rows.
	"deal_advice": generatedSummaryStoreDir,
	// One counter per seller, raised by triggers; no Go code writes it.
	"home_day_version":          "internal/compose",
	"home_day_version_everyone": "internal/compose",
	"home_priority_order":       "internal/compose/sellerday",
	"home_review":               "internal/compose/sellerday",
	"home_advice_revision":      "internal/compose/sellerday",
	"home_review_pending_mail":  "internal/compose/sellerday",
}

// sqlTarget is one write a literal performs: which table, by which verb, and
// which columns it names.
//
// cols is best-effort and only ever a FLOOR: an INSERT's parenthesised column
// list and an UPDATE's SET targets are read, and anything else — a fragment
// assembled at runtime, an INSERT … SELECT with no list — contributes none.
// Every reader of it has to treat an empty list as "unknown", never as "writes
// nothing".
type sqlTarget struct {
	table, verb string
	cols        []string
}

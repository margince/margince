// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../src/api/schema";
import { REPORT_SCHEMA } from "../../src/features/analytics/analytics.questions.testkit";
import {
  CLOSING,
  NO_SIGNATURE,
} from "../../src/testing/emailsignature.fixtures";
import {
  reportingStoryCatalog,
  reportingStoryEvaluation,
  reportingStoryFramework,
} from "../../src/testing/reporting.fixtures";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../src/testing/sendpermission.testkit";
import {
  aiCalls,
  aiHealth,
  aiProviderHealth,
  aiProviderKeys,
  aiRouting,
  aiUsage,
  aiUsageSummary,
  captureHealth,
  extensionIngestHealth,
  installationJurisdiction,
  jobHealth,
  recoveryHealth,
} from "./adminfixtures";
import * as ai from "./ai";
import * as booking from "./booking";
import * as calls from "./calls";
import * as capture from "./capture";
import * as dataTasks from "./datatasks";
import {
  agentUsageByUser,
  anna,
  approval,
  automationCatalog,
  brandt,
  captureActivity,
  knowledgeCorpora,
  passports,
  seats,
  seededLead,
} from "./fixtures";
import * as home from "./home";
import { importRoutes } from "./imports";
import * as insight from "./insight";
import * as lists from "./lists";
import * as records from "./records";
import { recordReferences } from "./references";
import { type MockRoute, notFound, nothingYet, page, reply } from "./server";
import * as session from "./session";
import * as work from "./work";

const empty = reply(page([]));

// Many routes are answered only so that the catch-all's list envelope never
// reaches a screen that reads an entity: that envelope takes the screen down.
//
// Order is behaviour. The first row that answers wins, so an exact row sits
// above any prefix row that would also match it.
export const routes: readonly MockRoute[] = [
  { path: "/me", handle: session.me },
  // The list envelope is no answer to the send check, and Send waits for one.
  {
    method: "POST",
    path: isPreviewDoor,
    handle: ({ route, json }) =>
      json(allowedPreview(previewedAddresses(route.request().postDataJSON()))),
  },
  ...importRoutes,
  { path: "/me/working-hours", handle: session.myWorkingHours },
  {
    method: "GET",
    path: "/me/email-signature",
    handle: reply(NO_SIGNATURE),
  },
  { method: "POST", path: "/emails:sign-off", handle: reply(CLOSING) },
  {
    method: "GET",
    path: "/me/notification-preferences",
    handle: reply(session.notificationPreferences),
  },
  {
    method: "GET",
    path: "/installation/oauth-apps",
    handle: session.oauthApps,
  },
  {
    method: "GET",
    path: (path) => path.startsWith("/installation/oauth-apps/"),
    handle: session.oauthApp,
  },
  {
    method: "GET",
    path: "/installation/settings",
    handle: reply(session.installationSettings),
  },
  {
    method: "GET",
    path: "/installation/agent-clients",
    handle: reply(session.agentClients),
  },
  {
    method: "GET",
    path: "/installation/configuration",
    handle: reply(session.installationConfiguration),
  },
  {
    method: "GET",
    path: "/finance/customer-payments",
    handle: reply({
      access_scope: "disconnected",
      state: "no_connection",
      linked_companies: 0,
      company_count: 0,
      invoice_count: 0,
      totals: [],
      customers: [],
      data: [],
      page: { has_more: false },
    }),
  },
  // An installation with the demo source composed in and nothing connected.
  {
    method: "GET",
    path: "/finance/source",
    handle: reply({
      available: [
        {
          provider: "offline_demo",
          description: "Made-up invoices for a demo.",
        },
      ],
    }),
  },
  // One website form, so the card draws a row with its verbs.
  {
    method: "GET",
    path: "/web-forms",
    handle: reply({
      data: [
        {
          id: "wf-contact",
          name: "Contact page",
          form_key: "e2eContactPageFormKey00000000000",
          sender: "browser",
          allowed_origins: ["https://www.example.com"],
          lead_origin: "website",
          owner_id: null,
          field_map: {},
          consent_required: false,
          consent_policy_version: null,
          consent_wording: null,
          redirect_url: null,
          success_message: null,
          state: "active",
          secret_configured: false,
          version: 1,
          created_at: "2026-09-01T09:00:00Z",
          updated_at: "2026-09-01T09:00:00Z",
          archived_at: null,
        },
      ],
      secrets_available: true,
    }),
  },
  // The anonymous reads the signed-out surface makes, by design.
  { path: "/embeddings/reindex/status", handle: session.reindexStatus },
  {
    path: "/embeddings/reindex/identities",
    handle: session.reindexIdentitiesRead,
  },
  { path: "/auth/capabilities", handle: session.authCapabilities },
  { path: "/assistant/profile", handle: reply(session.assistantProfile) },
  { path: () => true, handle: records.projects },
  {
    method: "PATCH",
    path: (path) => path.startsWith("/deals/"),
    handle: records.patchDeal,
  },
  {
    path: "/company/context/capabilities",
    handle: reply(session.companyContextCapabilities),
  },
  {
    method: "GET",
    path: "/installation/setup",
    handle: session.installationSetup,
  },
  // An undescribed installation has no company, which sends the shell into
  // onboarding.
  {
    path: "/company",
    when: (state) => state.undescribed,
    handle: nothingYet,
  },
  { method: "GET", path: "/onboarding/state", handle: session.onboardingState },
  { path: "/company", handle: reply(session.company) },
  { method: "GET", path: "/contacts", handle: reply(page([anna])) },
  { method: "POST", path: "/contacts", handle: records.createContact },
  {
    method: "POST",
    path: "/contacts/quick-capture",
    handle: records.quickCaptureContact,
  },
  { path: "/contacts/p-new", handle: reply(records.newContact) },
  { path: "/contacts/p-jonas", handle: reply(records.jonas) },
  { method: "POST", path: "/companies", handle: records.createCompany },
  {
    method: "GET",
    path: "/companies/o-new/link-candidates",
    handle: reply(records.newCompanyCandidates),
  },
  {
    method: "POST",
    path: "/companies/o-new/link-contacts",
    handle: reply({ data: [] }, 201),
  },
  { path: "/companies/o-new", handle: reply(records.newCompany) },
  { method: "POST", path: "/leads", handle: records.createLead },
  { path: "/leads/l-new", handle: reply(records.createdLead) },
  { method: "POST", path: "/deals", handle: records.createDeal },
  { path: "/contacts/p-anna", handle: reply(anna) },
  {
    path: `/contacts/${calls.CALLED_CONTACT}`,
    handle: reply(calls.calledContact),
  },
  {
    method: "GET",
    path: `/contacts/${calls.CALLED_CONTACT}/360`,
    handle: reply(calls.calledContact360),
  },
  { path: "/contacts/p-imported", handle: reply(records.importedContact) },
  {
    method: "GET",
    path: "/contacts/p-imported/360",
    handle: reply(records.importedContact360),
  },
  {
    method: "GET",
    path: /^\/contacts\/[^/]+\/360$/,
    handle: reply(records.contact360),
  },
  {
    method: "GET",
    path: /^\/activities\/[^/]+\/meeting-brief$/,
    handle: records.meetingBrief,
  },
  {
    method: "GET",
    path: /^\/contacts\/[^/]+\/brief$/,
    handle: reply(records.contactBrief),
  },
  {
    method: "GET",
    path: /^\/contacts\/[^/]+\/consent\/guard$/,
    handle: reply({ entries: [] }),
  },
  {
    method: "GET",
    path: "/contacts/p-anna/consent",
    handle: reply({ state: [], events: [] }),
  },
  { method: "GET", path: "/companies", handle: reply(page([brandt])) },
  {
    method: "GET",
    path: "/companies/o-imported/360",
    handle: reply(records.importedCompany360),
  },
  { path: "/companies/o-imported", handle: reply(records.importedCompany) },
  {
    method: "GET",
    path: /^\/companies\/[^/]+\/360$/,
    handle: reply(records.company360),
  },
  { path: "/companies/o-brandt", handle: reply(brandt) },
  { method: "GET", path: "/leads", handle: reply(page([seededLead])) },
  { method: "GET", path: "/leads/l-1", handle: reply(seededLead) },
  { method: "GET", path: "/lead-sources", handle: reply(records.leadSources) },
  {
    method: "GET",
    path: "/lead-disqualify-reasons",
    handle: reply(records.disqualifyReasons),
  },
  {
    method: "GET",
    path: "/leads/settings",
    handle: reply({
      first_response_enabled: false,
      first_response_target_minutes: 240,
    }),
  },
  { method: "PATCH", path: "/leads/l-1", handle: records.patchLead },
  {
    path: "/leads/l-1/score",
    handle: reply({ score: seededLead.score, explained: false }),
  },
  { path: "/leads/l-1/promote-preview", handle: reply({ outcome: "create" }) },
  {
    method: "POST",
    path: "/leads/l-1/promote",
    handle: records.promoteLead,
  },
  { path: "/users", handle: reply(page(seats)) },
  { method: "GET", path: "/records/references", handle: recordReferences },
  { path: "/users/names", handle: records.userNames },
  { path: "/pipelines", handle: reply(records.pipelines) },
  {
    method: "GET",
    path: "/filters/vocabulary",
    handle: lists.filterVocabulary,
  },
  { method: "POST", path: "/filters/preview", handle: lists.filterPreview },
  { method: "GET", path: "/lists", handle: empty },
  { method: "GET", path: "/views", handle: lists.listViews },
  { method: "POST", path: "/views", handle: lists.createView },
  { path: /^\/views\/([^/]+)$/, handle: lists.viewById },
  { method: "GET", path: "/deals", handle: records.listDeals },
  {
    method: "POST",
    path: /^\/deals\/([^/]+)\/advance$/,
    handle: records.advanceDeal,
  },
  {
    path: (path) =>
      path.startsWith("/deals/") && path.endsWith("/stakeholders"),
    handle: empty,
  },
  {
    method: "GET",
    path: /^\/deals\/([^/]+)\/commitments$/,
    handle: reply({ data: [], complete: true, has_more: false }),
  },
  {
    method: "GET",
    path: /^\/deals\/([^/]+)\/win-evidence$/,
    handle: records.getDealWinEvidence,
  },
  {
    method: "GET",
    path: /^\/deals\/([^/]+)\/commitments$/,
    handle: reply({ data: [], has_more: false, complete: true }),
  },
  {
    method: "GET",
    path: /^\/deals\/[^/]+\/products$/,
    handle: reply({
      data: [],
      tag: "empty",
    } satisfies components["schemas"]["DealProductListResponse"]),
  },
  {
    method: "GET",
    path: /^\/deals\/([^/]+)\/lines$/,
    handle: records.getDealCommercial,
  },
  {
    method: "GET",
    path: /^\/deals\/([^/]+)\/win-billing-preview$/,
    handle: records.getDealWinBillingPreview,
  },
  { path: (path) => path.startsWith("/deals/"), handle: records.getDeal },
  { method: "GET", path: "/magic", handle: reply(work.magicReceipt) },
  { method: "GET", path: "/brief", handle: work.getBrief },
  { method: "POST", path: "/brief", handle: work.runBrief },
  {
    method: "POST",
    path: /^\/brief\/items\/([^/]+)\/(act|dismiss)$/,
    handle: work.markBriefItem,
  },
  // The fixture approval names no record, so a record page's own read is empty.
  {
    path: "/approvals",
    handle: ({ url, json }) =>
      json(page(url.searchParams.has("target_entity_id") ? [] : [approval])),
  },
  {
    method: "GET",
    path: "/approvals/pending-count",
    handle: reply({ count: 1, as_of: "2026-07-06T08:00:00Z" }),
  },
  {
    method: "GET",
    path: "/worklist",
    when: (state) => state.options.callTasks === true,
    handle: reply(calls.callTasksWorklist),
  },
  { method: "GET", path: "/worklist", handle: reply(work.worklist) },
  // Weekly for a rep with no closed week and no plan yet. An empty list page is
  // no answer to either read, and the plan panel would take the page down.
  { method: "GET", path: "/weekly-reviews/latest", handle: nothingYet },
  {
    method: "GET",
    path: "/weekly-plans/current",
    handle: reply(notFound, 404),
  },
  {
    method: "GET",
    path: "/home/deals",
    when: (state) => state.options.homeWalk === true,
    handle: reply(home.homeWalkDeals),
  },
  {
    method: "GET",
    path: "/home/deals",
    when: (state) => state.options.callTasks === true,
    handle: reply(home.homeCallTasksDeals),
  },
  { method: "GET", path: "/home/deals", handle: reply(home.homeDeals) },
  {
    method: "GET",
    path: "/home/deals/rows",
    handle: ({ json, url }) =>
      json(home.homeDealRows(url.searchParams.getAll("id"))),
  },
  { method: "GET", path: "/home/done", handle: reply(home.homeDone) },
  { method: "GET", path: work.isOneApproval, handle: reply(approval) },
  {
    method: "POST",
    path: (path) => path.startsWith("/approvals/"),
    handle: work.decideApproval,
  },
  {
    method: "GET",
    path: "/activities/a-quarterly",
    handle: reply(insight.quarterlyReview),
  },
  { method: "GET", path: "/activities/latest-inbound", handle: empty },
  {
    method: "GET",
    path: /^\/activities\/([^/]+)$/,
    handle: calls.activityById,
  },
  { method: "POST", path: "/activities", handle: work.logActivity },
  {
    method: "POST",
    path: /^\/activities\/([^/]+)\/relink$/,
    handle: work.relinkActivity,
  },
  { path: "/activities", handle: work.listActivities },
  { path: "/consent-purposes", handle: reply(work.consentPurposes) },
  { path: "/data-subject-requests", handle: empty },
  { method: "GET", path: "/passports", handle: reply({ data: passports }) },
  { path: "/audit-log", handle: work.auditLog },
  { path: "/automations/catalog", handle: reply({ data: automationCatalog }) },
  { method: "GET", path: "/automations", handle: work.listAutomations },
  {
    path: (path) => path.startsWith("/automations/"),
    handle: work.automationById,
  },
  { path: "/scheduling/profile", handle: reply(booking.schedulingProfile) },
  {
    path: "/public/booking/host-1/profile",
    handle: reply(booking.schedulingProfile),
  },
  { path: "/scheduling/calendars", handle: reply(booking.calendars) },
  // Both answer a bare array, so the empty list page would break the cards.
  { path: "/scheduling/team-candidates", handle: reply([]) },
  { path: "/scheduling/team-requests", handle: reply([]) },
  { path: "/scheduling/team-links", handle: reply([]) },
  {
    path: "/public/meeting/guest-booking",
    handle: reply(booking.guestBooking),
  },
  {
    path: "/public/booking/host-1/availability",
    handle: reply(booking.hostAvailability),
  },
  { path: "/availability", handle: reply(booking.availability) },
  { path: "/search", handle: insight.search },
  { path: "/analytics/context", handle: reply(insight.analyticsContext) },
  // The explain drawer draws no amount before the schema marks the money columns.
  { path: "/analytics/schema", handle: reply(REPORT_SCHEMA) },
  { path: "/forecast", handle: reply(insight.forecast) },
  { path: "/analytics/framework", handle: reply(reportingStoryFramework) },
  { path: "/analytics/metrics", handle: reply(reportingStoryCatalog) },
  { path: "/analytics/evaluate", handle: reply(reportingStoryEvaluation) },
  {
    path: (path) =>
      path.startsWith("/reports/") && path.endsWith("/derivation"),
    handle: insight.reportDerivation,
  },
  {
    path: (path) =>
      path.startsWith("/reports/") && !path.includes("/derivation"),
    handle: insight.report,
  },
  // Entity reads the 360 fires.
  {
    method: "GET",
    path: (path) => path.endsWith("/partner"),
    handle: nothingYet,
  },
  {
    path: (path) => path.endsWith("/hierarchy-rollup"),
    handle: reply(insight.hierarchyRollup),
  },
  // The context panel reads `{sections: []}`. Matched by substring, so any
  // later `/context` route needs its own row above this one.
  {
    path: (path) => path.includes("/context"),
    handle: reply({ anchor: { type: "contact", id: "x" }, sections: [] }),
  },
  { path: "/capture/activity", handle: reply(captureActivity) },
  { path: "/capture/activity/workspace", handle: reply(captureActivity) },
  {
    method: "GET",
    path: "/knowledge/corpora",
    handle: reply(knowledgeCorpora),
  },
  { path: "/installation/license", handle: ai.license },
  {
    method: "GET",
    path: "/installation/jurisdiction",
    handle: reply(installationJurisdiction),
  },
  { method: "GET", path: "/ai/routing", handle: reply(aiRouting) },
  { path: "/ai/status", handle: ai.aiStatus },
  { path: "/ai/budget", handle: ai.aiBudget },
  { path: "/ai/health", handle: reply(aiHealth) },
  { path: "/ai/usage", handle: reply(aiUsage) },
  { path: "/ai/usage/summary", handle: reply(aiUsageSummary) },
  { method: "GET", path: "/ai/agent-usage", handle: reply(agentUsageByUser) },
  { method: "GET", path: "/ai/provider-keys", handle: reply(aiProviderKeys) },
  // The cold start binds the model only after the vendor accepts the key.
  {
    method: "POST",
    path: /^\/ai\/provider-keys\/([^/]+)\/test$/,
    handle: ({ json, params }) =>
      json({ provider: params[0], ok: true, key_confirmed: true }),
  },
  { path: "/ai/provider-health", handle: reply(aiProviderHealth) },
  { method: "GET", path: "/ai/calls", handle: reply(aiCalls) },
  { path: "/ai/call-stats", handle: ai.callStats },
  { path: "/ai/call-stats/flow", handle: ai.callStatsFlow },
  { method: "GET", path: "/ai/task-overrides", handle: reply({}) },
  { path: "/ai/routing/schema", handle: reply({}) },
  { method: "GET", path: "/admin/data-tasks", handle: dataTasks.list },
  {
    method: "POST",
    path: "/admin/data-tasks/control",
    handle: dataTasks.control,
  },
  { path: "/admin/job-health", handle: reply(jobHealth) },
  { path: "/admin/capture-health", handle: reply(captureHealth) },
  { path: "/admin/recovery-health", handle: reply(recoveryHealth) },
  {
    path: "/admin/extension-ingest-health",
    handle: reply(extensionIngestHealth),
  },
  { path: "/capture/settings", handle: capture.captureSettings },
  { path: "/capture/senders", handle: capture.senders },
  {
    path: "/capture/contacts-awaiting-decision",
    handle: capture.awaitingDecision,
  },
  { path: "/capture/held-threads", handle: capture.heldThreads },
  { path: "/me/linkedin-reach", handle: capture.linkedInReach },
  {
    path: (path) =>
      path.startsWith("/capture/senders/") && path.endsWith("/decision"),
    handle: capture.senderDecision,
  },
  { path: "/capture/counterparty-holds", handle: capture.counterpartyHolds },
  {
    path: (path) => path.startsWith("/capture/counterparty-holds/"),
    handle: capture.releaseHold,
  },
  {
    path: (path) =>
      path.startsWith("/connectors/") && path.endsWith("/mail-posture"),
    handle: capture.mailPosture,
  },
  { path: "/connectors", handle: capture.connectors },
  { path: "/agent-tools", handle: reply(capture.agentTools) },
];

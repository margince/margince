// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../src/api/schema";
import {
  briefManager,
  briefReady,
  briefWithPlan,
} from "../../src/components/meetingbrief/fixtures";
import {
  anna,
  brandt,
  deals,
  MEETING_ACTIVITY,
  seats,
  seededLead,
  stages,
} from "./fixtures";
import { type Handler, PASS, page } from "./server";

export const versionSkew = {
  title: "Conflict",
  detail: "version skew — reload and retry",
  code: "version_skew",
};

// projectmock.ts answers the project paths and passes on every other one.
export const projects: Handler = async (
  { route, path, method, json },
  { projectState },
) =>
  (await projectState.handle(route, path, method, json)) ? undefined : PASS;

// The patch is remembered, so the screen's refetch after a save reads it.
export const patchDeal: Handler = ({ route, path, json }, { dealPatches }) => {
  const id = path.slice("/deals/".length);
  const base = deals.find((deal) => deal.id === id) ?? deals[0];
  const body = route.request().postDataJSON();
  dealPatches[id] = { ...dealPatches[id], ...body };
  return json({ ...base, ...dealPatches[id] });
};

// The server's choice: the primary address, else the first one.
function primaryEmailOf(
  emails: readonly { email: string; is_primary?: boolean }[],
): string | null {
  return (emails.find((row) => row.is_primary) ?? emails[0])?.email ?? null;
}

export const createContact: Handler = (
  { route, json },
  { recordReferences },
) => {
  const body = route.request().postDataJSON();
  recordReferences.set("contact:p-new", {
    id: "p-new",
    name: String(body.full_name),
    archived: false,
  });
  return json(
    {
      ...anna,
      id: "p-new",
      full_name: String(body.full_name),
      title: body.title ?? null,
      emails: body.emails ?? [],
      primary_email: primaryEmailOf(body.emails ?? []),
      captured_by: "human:u1",
      source: "manual",
    },
    201,
  );
};

// The quick path's answer: the contact, plus the employer fields the real
// endpoint adds.
export const quickCaptureContact: Handler = (
  { route, json },
  { recordReferences },
) => {
  const body = route.request().postDataJSON();
  recordReferences.set("contact:p-new", {
    id: "p-new",
    name: String(body.full_name),
    archived: false,
  });
  const emails = body.email
    ? [{ email: String(body.email), is_primary: true }]
    : [];
  return json(
    {
      contact: {
        ...anna,
        id: "p-new",
        full_name: String(body.full_name),
        title: body.title ?? null,
        emails,
        primary_email: primaryEmailOf(emails),
        captured_by: "human:u1",
        source: "manual",
      },
      company_id: null,
      company_created: false,
    },
    201,
  );
};

export const newContact = { ...anna, id: "p-new", full_name: "Peter Neu" };

// The contact the search fixture finds through Brandt, so opening that hit
// lands on its own record.
export const jonas = {
  ...anna,
  id: "p-jonas",
  full_name: "Jonas Weiß",
  title: "Fleet manager",
  emails: [],
  primary_email: null,
};

export const createCompany: Handler = (
  { route, json },
  { recordReferences },
) => {
  const body = route.request().postDataJSON();
  recordReferences.set("company:o-new", {
    id: "o-new",
    name: String(body.display_name),
    archived: false,
  });
  return json(
    {
      ...brandt,
      id: "o-new",
      display_name: String(body.display_name),
      industry: body.industry ?? null,
      domains: body.domains ?? [],
      captured_by: "human:u1",
      source: "manual",
    },
    201,
  );
};

// Contacts on the new company's domain that are not linked to it yet.
export const newCompanyCandidates = {
  data: [
    {
      contact_id: "p-anja",
      full_name: "Anja Petersen",
      title: "Head of Procurement",
      email: "anja.petersen@nordlicht-logistik.example",
    },
    {
      contact_id: "p-jonas",
      full_name: "Jonas Weber",
      email: "j.weber@nordlicht-logistik.example",
      employer: { company_id: "o-brandt", company_name: brandt.display_name },
    },
  ],
  truncated: false,
};

export const newCompany = {
  ...brandt,
  id: "o-new",
  display_name: "Neue Firma GmbH",
};

// A company and a contact the CSV importer created from an upload named
// "pipedrive-export". The administrator who ran it holds captured_by, and the
// source is the importer's stamp.
export const importedCompany = {
  ...brandt,
  id: "o-imported",
  display_name: "Hafenwerk Logistik GmbH",
  source: "mirror:csv:pipedrive-export:company:co-12",
};

export const importedContact = {
  ...anna,
  id: "p-imported",
  full_name: "Mara Lindqvist",
  emails: [],
  primary_email: null,
  captured_by: "human:u1",
  source: "mirror:csv:pipedrive-export:contact:p-9",
};

function newLead(fields: {
  full_name: string | null;
  email: string | null;
  company_name: string | null;
}) {
  return {
    id: "l-new",
    workspace_id: "w",
    ...fields,
    status: "new",
    score: 0,
    captured_by: "human:u1",
    source: "manual",
    version: 1,
    created_at: "2026-07-06T08:00:00Z",
    updated_at: "2026-07-06T08:00:00Z",
  };
}

export const createLead: Handler = ({ route, json }, { recordReferences }) => {
  const body = route.request().postDataJSON();
  recordReferences.set("lead:l-new", {
    id: "l-new",
    name: body.full_name?.trim() || body.email?.trim() || null,
    archived: false,
  });
  return json(
    newLead({
      full_name: body.full_name ?? null,
      email: body.email ?? null,
      company_name: body.company_name ?? null,
    }),
    201,
  );
};

export const createdLead = newLead({
  full_name: "Lena Neu",
  email: "lena@neu.example",
  company_name: null,
});

export const createDeal: Handler = ({ route, json }, { recordReferences }) => {
  const body = route.request().postDataJSON();
  recordReferences.set("deal:d-new", {
    id: "d-new",
    name: String(body.name),
    archived: false,
  });
  return json(
    {
      ...deals[0],
      id: "d-new",
      name: String(body.name),
      // Both halves echoed as sent. A deal created with no currency comes
      // back with none, as the real server returns an unpriced deal.
      amount_minor: body.amount_minor ?? null,
      currency: body.currency ?? null,
      stage_id: String(body.stage_id),
    },
    201,
  );
};

// The contact page's one composite read. The contract requires `contact`.
export const contact360 = {
  as_of: "2026-06-20T09:00:00Z",
  contact: anna,
  // A booked meeting, so the meetings tab has a "Brief me" to press.
  next_meeting: {
    activity_id: MEETING_ACTIVITY,
    starts_at: "2026-06-24T13:00:00Z",
    subject: "Retrofit-Abstimmung",
    participants: [{ contact_id: "p-anna", full_name: "Anna Weber" }],
  },
  last_inbound_at: "2026-06-18T08:00:00Z",
  last_outbound_at: "2026-06-19T08:00:00Z",
  sections_omitted: [],
};

// The same fixtures the stories and unit tests read, so a story cannot show
// a surface the e2e run never serves.
export const meetingBrief: Handler = ({ json }, { options }) => {
  switch (options.meetingBrief) {
    case "plan":
      return json(briefWithPlan);
    case "manager":
      return json(briefManager);
    default:
      return json(briefReady);
  }
};

export const contactBrief = {
  contact_id: "p-anna",
  generated_at: "2026-06-20T09:00:00Z",
  generated_by: { kind: "agent", agent: "brief" },
  sentences: [],
};

export const importedContact360 = { ...contact360, contact: importedContact };

// The company side of the contact 360. `company` and `as_of` are required,
// and every section is readable and empty, as on a fresh account.
export const company360 = {
  as_of: "2026-06-20T09:00:00Z",
  company: brandt,
  sections_omitted: [],
};

export const importedCompany360 = { ...company360, company: importedCompany };

const vocabularyRow = {
  sort_order: 0,
  active: true,
  system: true,
  lead_count: 0,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

// The administered lead vocabularies, as a fresh installation ships them.
export const leadSources = {
  data: [
    ["manual", "Created manually", "neutral"],
    ["inbound", "Inbound", "high"],
    ["webform", "Web form", "high"],
    ["referral", "Referral", "high"],
    ["import", "Import", "low"],
    ["crawl", "Web research", "low"],
  ].map(([key, label, intent], i) => ({
    id: `src-${key}`,
    key,
    label,
    intent,
    ...vocabularyRow,
    sort_order: (i + 1) * 10,
  })),
  discovered: [],
};

export const disqualifyReasons = {
  data: ["Not a good fit", "Bad timing", "No budget"].map((label, i) => ({
    id: `reason-${i + 1}`,
    label,
    ...vocabularyRow,
    sort_order: (i + 1) * 10,
  })),
};

export const patchLead: Handler = ({ route, json }) => {
  const body = route.request().postDataJSON();
  return json({ ...seededLead, ...body, version: seededLead.version + 1 });
};

export const promotedLead = {
  contact: {
    ...anna,
    id: "p-new",
    full_name: "Jonas Petersen",
    converted_from_lead_id: "l-1",
  },
  merged: false,
  lead_id: "l-1",
};

export const promoteLead: Handler = ({ json }, { recordReferences }) => {
  recordReferences.set("contact:p-new", {
    id: promotedLead.contact.id,
    name: promotedLead.contact.full_name,
    archived: false,
  });
  return json(promotedLead);
};

// Names only the ids asked about. An id the roster does not hold is absent,
// as the real endpoint answers.
export const userNames: Handler = ({ url, json }) => {
  const asked = new Set(url.searchParams.getAll("id"));
  return json({
    data: seats
      .filter((seat) => asked.has(seat.id))
      .map(({ id, display_name }) => ({ id, display_name })),
  });
};

// Two boards, because the deals screen keeps the pipeline in the address.
// With the default alone, a screen that ignores the choice looks the same.
export const pipelines = page([
  {
    id: "pl",
    workspace_id: "w",
    name: "Sales",
    is_default: true,
    position: 0,
    stages,
  },
  {
    id: "pl-partner",
    workspace_id: "w",
    name: "Partner",
    is_default: false,
    position: 1,
    stages: [
      {
        id: "s-partner",
        workspace_id: "w",
        pipeline_id: "pl-partner",
        name: "Referred",
        position: 1,
        semantic: "open",
        win_probability: 30,
      },
    ],
  },
]);

// The board reads the list, so the list shows the writes the detail shows. A
// board column asks for one stage, and the server answers only that stage. The
// cursor is the offset of the next page, as a keyset server's is opaque.
export const listDeals: Handler = ({ json, url }, { dealPatches }) => {
  const stageId = url.searchParams.get("stage_id");
  const current = deals.map((deal) => ({ ...deal, ...dealPatches[deal.id] }));
  const rows = stageId
    ? current.filter((deal) => deal.stage_id === stageId)
    : current;
  const from = Number(url.searchParams.get("cursor") ?? 0);
  const limit = Number(url.searchParams.get("limit") ?? rows.length);
  const more = from + limit < rows.length;
  return json({
    data: rows.slice(from, from + limit),
    page: { next_cursor: more ? String(from + limit) : null, has_more: more },
  });
};

const winEvidenceRequired = {
  title: "Unprocessable",
  status: 422,
  code: "validation_error",
  details: {
    errors: [
      {
        field: "won_without_contract_reason",
        code: "win_evidence_required",
        message:
          "a won deal needs a signed contract with its paper attached, or a reason why there is none",
      },
    ],
  },
};

// The advance is remembered, and held to If-Match like the lead PATCH. A UI
// that forgets the header, or sends a stale version, fails here loudly.
export const advanceDeal: Handler = (
  { route, params, json },
  { dealPatches, projectState },
) => {
  const target = deals.find((deal) => deal.id === params[0]);
  if (!target) {
    return json({ title: "Not Found" }, 404);
  }
  const current = dealPatches[target.id]?.version ?? target.version;
  if (route.request().headers()["if-match"] !== String(current)) {
    return json(versionSkew, 409);
  }
  // A win needs a signed contract (none is seeded) or a stated reason, as
  // deals/deal_advance.go's ensureWinEvidence demands.
  const advance = route.request().postDataJSON();
  if (advance.status === "won" && !advance.won_without_contract_reason) {
    return json(winEvidenceRequired, 422);
  }
  const wasWon = (dealPatches[target.id]?.status ?? target.status) === "won";
  dealPatches[target.id] = {
    ...dealPatches[target.id],
    stage_id: advance.to_stage_id,
    status: advance.status ?? "open",
    won_without_contract_reason: advance.won_without_contract_reason ?? null,
    version: current + 1,
  };
  // Only the move into won starts the delivery it was sold for.
  if (advance.status === "won" && !wasWon) {
    projectState.startDelivery(
      dealPatches[target.id]?.project_id ?? target.project_id,
      { id: target.id, name: target.name },
    );
  }
  return json({ ...target, ...dealPatches[target.id] });
};

// No contract is seeded on any deal, so a win always has to say why.
export const getDealWinEvidence: Handler = ({ json }) =>
  json({ has_signed_contract: false });

export const getDeal: Handler = ({ path, json }, { dealPatches }) => {
  const base = deals.find((deal) => path.endsWith(deal.id)) ?? deals[0];
  return json({ ...base, ...dealPatches[base.id] });
};

export const getDealCommercial: Handler = ({ params, json }) =>
  json({
    deal_id: params[0],
    mode: "estimate",
    commercial_revision: 0,
    currency: "EUR",
    lines: [],
    complete: false,
    missing: ["lines"],
    money_withheld: false,
    writable: true,
  } satisfies components["schemas"]["DealCommercial"]);

export const getDealWinBillingPreview: Handler = (
  { params, json },
  { dealPatches },
) => {
  const base = deals.find((deal) => deal.id === params[0]) ?? deals[0];
  const deal = { ...base, ...dealPatches[base.id] };
  return json({
    currency: deal.currency,
    unit_price_minor: deal.amount_minor,
    contract_total_minor: deal.amount_minor,
    difference_minor: 0,
  } satisfies components["schemas"]["WinBillingPreview"]);
};

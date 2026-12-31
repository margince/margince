// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { jsonResponse } from "../../testing/company.fixtures";
import type { FactActs } from "./companyfactacts";

type CompanyFact = components["schemas"]["CompanyFact"];
type SiteReadReport = components["schemas"]["SiteReadReport"];

/** A fact the website reader found, as the server stores it. */
export function readFact(
  over: Partial<CompanyFact> & Pick<CompanyFact, "field" | "value">,
): CompanyFact {
  const key = over.value.toLowerCase();
  return {
    id: `f-${over.field}-${key}`,
    category: "offering",
    value_key: key,
    source: "site_read",
    captured_by: "agent:deepread",
    evidence_snippet: `Read more about ${over.value} on this page.`,
    source_url: "https://brandt.example/services",
    confidence: 0.9,
    retrieved_at: "2026-07-17T08:04:00Z",
    updated_at: "2026-07-17T08:04:00Z",
    version: 3,
    ...over,
  };
}

/** A finished read of the company's website. */
export function siteRead(over: Partial<SiteReadReport> = {}): SiteReadReport {
  return {
    read_id: "rd-1",
    company_id: "o-1",
    seed_url: "https://brandt.example",
    status: "done",
    pages: [],
    skipped: [],
    proposal_ids: [],
    fact_count: 0,
    created_at: "2026-07-17T08:00:00Z",
    finished_at: "2026-07-17T08:05:00Z",
    ...over,
  };
}

/** A company's facts across the groups, with two that need a check. */
export const SAMPLE_FACTS: readonly CompanyFact[] = [
  ...[
    "Clamping systems",
    "Rotary tables",
    "Linear guide units",
    "Servo spindles",
    "Loading robots",
    "Valve blocks",
    "Coolant pumps",
    "Tool changers",
    "Precision gear sets",
    "Hydraulic presses for forged and cast parts up to 1,200 tonnes",
  ].map((value) => readFact({ field: "product", value })),
  readFact({
    field: "service",
    value: "Machine retrofit",
    confidence: 0.2,
  }),
  readFact({ field: "service", value: "Spare part delivery" }),
  readFact({
    category: "signal",
    field: "named_customer",
    value: "Kaufhaus Norde",
    verified_at: "2026-07-18T08:00:00Z",
  }),
  readFact({
    category: "company",
    field: "location",
    value: "+49 40 5550 1288",
    suspect_reason: "phone_shaped_location",
  }),
  readFact({
    category: "company",
    field: "founded_year",
    value: "1998",
    source: "human",
    captured_by: "human:u1",
    evidence_snippet: null,
    source_url: null,
    confidence: null,
  }),
];

/** Verbs that write nothing, for a part drawn without its chapter. */
export const IDLE_ACTS: FactActs = {
  busy: new Map(),
  refused: new Map(),
  forget: () => {},
  confirm: async () => true,
  confirmTicked: async () => true,
  correct: () => {},
  remove: () => {},
  removeTicked: () => {},
};

export type FactWriteCall = Readonly<{
  method: string;
  path: string;
  ifMatch: string | null;
  body?: unknown;
}>;

/**
 * The fact endpoints over a list that remembers its writes. `refuse` answers a
 * write in the server's place.
 */
export function factServer(
  seed: readonly CompanyFact[],
  refuse?: (call: FactWriteCall) => Response | undefined,
) {
  let held = [...seed];
  const writes: FactWriteCall[] = [];
  const answer = async (request: Request): Promise<Response | undefined> => {
    const path = decodeURIComponent(new URL(request.url).pathname);
    const [, key] = path.split("/facts/");
    if (!path.endsWith("/facts") && key === undefined) {
      return undefined;
    }
    if (request.method === "GET") {
      return jsonResponse({ data: held });
    }
    const call: FactWriteCall = {
      method: request.method,
      path,
      ifMatch: request.headers.get("If-Match"),
      body: request.body ? await request.clone().json() : undefined,
    };
    writes.push(call);
    const refusal = refuse?.(call);
    if (refusal) {
      return refusal;
    }
    if (key === undefined) {
      const added = readFact({
        field: "product",
        value: "",
        ...(call.body ?? {}),
        id: "f-added",
        source: "human",
        captured_by: "human:u1",
      });
      held = [...held, added];
      return jsonResponse(added, 201);
    }
    const [address = ""] = key.split("/confirm");
    const isAddressed = (fact: CompanyFact) =>
      `${fact.field}:${fact.value_key}` === address;
    if (request.method === "DELETE") {
      held = held.filter((fact) => !isAddressed(fact));
      return new Response(null, { status: 204 });
    }
    held = held.map((fact) =>
      isAddressed(fact)
        ? {
            ...fact,
            ...(call.body ?? {}),
            source: call.method === "PATCH" ? "human" : fact.source,
            verified_at: "2026-07-18T08:00:00Z",
            suspect_reason: null,
            version: (fact.version ?? 0) + 1,
          }
        : fact,
    );
    return jsonResponse(held.find(isAddressed));
  };
  return { answer, writes };
}

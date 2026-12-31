// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { jsonResponse, readFact } from "../../testing/company.fixtures";
import type { FactActs } from "./companyfactacts";

type CompanyFact = components["schemas"]["CompanyFact"];
type SiteReadReport = components["schemas"]["SiteReadReport"];

/** A finished read of the company's website. */
export function siteRead(over: Partial<SiteReadReport> = {}): SiteReadReport {
  return {
    read_id: "rd-1",
    company_id: "o-1",
    seed_url: "https://brandt.example",
    status: "done",
    status_code: null,
    status_detail: null,
    next_attempt_at: null,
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

const addressOf = (fact: CompanyFact) => `${fact.field}:${fact.value_key}`;

async function writeCallOf(
  request: Request,
  path: string,
): Promise<FactWriteCall> {
  return {
    method: request.method,
    path,
    ifMatch: request.headers.get("If-Match"),
    body: request.body ? await request.clone().json() : undefined,
  };
}

function addedFact({ body }: FactWriteCall): CompanyFact {
  return readFact({
    field: "product",
    value: "",
    ...(body ?? {}),
    id: "f-added",
    source: "human",
    captured_by: "human:u1",
  });
}

// A correction makes the fact a person's own; a confirm keeps where it is from.
function checkedFact(
  fact: CompanyFact,
  { method, body }: FactWriteCall,
): CompanyFact {
  return {
    ...fact,
    ...(body ?? {}),
    source: method === "PATCH" ? "human" : fact.source,
    verified_at: "2026-07-18T08:00:00Z",
    suspect_reason: null,
    version: (fact.version ?? 0) + 1,
  };
}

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
  const drop = (address: string) => {
    held = held.filter((fact) => addressOf(fact) !== address);
  };
  const write = (call: FactWriteCall, key: string | undefined): Response => {
    if (key === undefined) {
      const added = addedFact(call);
      held = [...held, added];
      return jsonResponse(added, 201);
    }
    const [address = ""] = key.split("/confirm");
    if (call.method === "DELETE") {
      drop(address);
      return new Response(null, { status: 204 });
    }
    held = held.map((fact) =>
      addressOf(fact) === address ? checkedFact(fact, call) : fact,
    );
    return jsonResponse(held.find((fact) => addressOf(fact) === address));
  };
  const answer = async (request: Request): Promise<Response | undefined> => {
    const path = decodeURIComponent(new URL(request.url).pathname);
    const [, key] = path.split("/facts/");
    if (!path.endsWith("/facts") && key === undefined) {
      return undefined;
    }
    if (request.method === "GET") {
      return jsonResponse({ data: held });
    }
    const call = await writeCallOf(request, path);
    writes.push(call);
    const refusal = refuse?.(call);
    if (!refusal) {
      return write(call, key);
    }
    // A fact answered as not found is no longer listed either.
    if (refusal.status === 404) drop(key?.split("/confirm")[0] ?? "");
    return refusal;
  };
  return { answer, writes };
}

import type { QueryKey } from "@tanstack/react-query";
import { dealBillingDependants } from "./dealbillingkeys";
import type { EntityKind } from "./entity";
import { LISTS_KEY } from "./listkeys";
import { worklistKey } from "./workkeys";

// Which cached reads render a record's timeline. Writing an activity has to
// invalidate ALL of them, and they are not the same set for every record kind:
// every record page reads older pages and narrowed reads through its own
// ["activities", kind, id] query, while the company, contact and project
// pages draw the FIRST page out of the composite 360 payload and fetch
// nothing under that key until the reader asks for more. A mutation that
// names only the first key writes successfully and shows nothing, which reads
// exactly like a broken endpoint.
//
// Derived here once rather than spelled at each mutation site, so a new screen
// that renders a timeline from a different read is fixed in one place.

// The record's own timeline read, which every record kind has.
export const timelineBaseKey = (
  entityType: EntityKind,
  entityId: string,
): QueryKey => ["activities", entityType, entityId];

/** The newest reading of one transcript, and the summary it shows. */
export const transcriptReadLatestKey = (activityId: string): QueryKey => [
  "transcript-read-latest",
  activityId,
];

/**
 * Whether a key is a transcript's newest reading. It carries words drawn from
 * the transcript, which an erasure deletes on the server while a page is open.
 */
export function isTranscriptReadingRead(key: QueryKey): boolean {
  return key.length === 2 && key[0] === "transcript-read-latest";
}

/**
 * Whether a key is a record's timeline read, under any filters or page.
 *
 * Every row a timeline serves carries whether the reader may change it, and
 * that answer includes record grants, which expire and are revoked elsewhere.
 * A cached page therefore keeps enabling an edit the server now refuses, or
 * keeps one disabled after a grant arrives.
 */
export function isTimelineRead(key: QueryKey): boolean {
  return (
    Array.isArray(key) &&
    key.length >= 3 &&
    key[0] === "activities" &&
    typeof key[1] === "string" &&
    typeof key[2] === "string"
  );
}

/**
 * The reads that draw a record's timeline rows. That is its own read, and the
 * composite read that seeds its first page when the record kind has one.
 */
export function timelineReadKeys(
  entityType: EntityKind,
  entityId: string,
): QueryKey[] {
  const keys = [timelineBaseKey(entityType, entityId)];
  const seed = TIMELINE_SEED_KEYS[entityType]?.(entityId);
  if (seed) {
    keys.push(seed);
  }
  return keys;
}

export function entityTimelineKeys(
  entityType: EntityKind,
  entityId: string,
): QueryKey[] {
  const keys = timelineReadKeys(entityType, entityId);
  const derived = DERIVED_FROM_TIMELINE[entityType]?.(entityId);
  if (derived) {
    keys.push(derived);
  }
  if (entityType === "deal") {
    keys.push(
      dealKey(entityId),
      ["deals"],
      DEAL_COVERAGE_KEY,
      ["company-coverage"],
      ...EVERY_COMPANY_TIMELINE,
      ...EVERY_PROJECT_TIMELINE,
    );
  }
  return keys;
}

const COMPANY_360_KEY = (id: string): QueryKey => ["company360", id];

// The composite reads that carry a timeline's first page, by record kind —
// spelled the way each page's own query spells its key.
const TIMELINE_SEED_KEYS: Partial<
  Record<EntityKind, (entityId: string) => QueryKey>
> = {
  company: (id) => COMPANY_360_KEY(id),
  contact: (id) => ["contact360", id],
  project: (id) => ["project", id, "360"],
};

// Reads WRITTEN FROM a record rather than showing it. The deal status card
// says what the deal's own fields and its activity MEAN, so anything that
// moves either leaves it describing a deal that has since changed — and unlike
// a timeline visibly missing its newest row, a stale sentence reads as a
// current judgement.
//
// It is derived from BOTH halves, which is why it has a helper of its own
// below as well as a place here: logging an activity reaches it through the
// timeline keys, and advancing a stage or editing the value reaches it through
// dealRecordKeys. A card naming a stage the deal has left is the failure this
// prevents.
const DERIVED_FROM_TIMELINE: Partial<
  Record<EntityKind, (entityId: string) => QueryKey>
> = {
  deal: (id) => DEAL_STATUS_KEY(id),
};

const dealKey = (id: string): QueryKey => ["deal", id];

const DEAL_STATUS_KEY = (id: string): QueryKey => ["deal-status", id];

// A deal's outcome reviews hang off its CLOSING rather than off the deal, and
// the panel reads them AGAINST the deal record: each review is captioned as
// this closing's or an earlier one by comparing its closing_occurrence_id with
// the deal's. Two reads answering one comparison have to move together, which
// is why this key appears twice below — in dealRecordKeys, so a write that
// moves the deal moves them both, and in isRecordRead, so the minute-long
// cadence does. Left out of either, the deal advances to a closing somebody
// else has already reviewed and the panel goes on saying nobody has.
//
// Exported because the reader spells its query key with it too
// (outcomereview.queries.ts): one helper, so the writer cannot invalidate a key
// the reader does not read under.
export const dealOutcomeReviewsKey = (dealId: string): QueryKey => [
  "deals",
  dealId,
  "outcome-reviews",
];

// The deal's stage moves, which the ladder and Days in stage count from.
export const dealStageHistoryKey = (dealId: string): QueryKey => [
  "deal-stage-history",
  dealId,
];

// Which cached reads a write to the DEAL RECORD itself invalidates — a stage
// advance, an amount, a close date. Spelled once here so a new writer picks up
// the derived reads by using the helper rather than by remembering them.
export function dealRecordKeys(dealId: string): QueryKey[] {
  return [
    dealKey(dealId),
    dealOutcomeReviewsKey(dealId),
    ...derivedRecordKeys("deal", dealId),
  ];
}

// The reads a write that can move the deal's stage invalidates: the record's,
// and its stage moves. An edit that moves no stage leaves those unread.
export function dealStageMoveKeys(dealId: string): QueryKey[] {
  return [...dealRecordKeys(dealId), dealStageHistoryKey(dealId)];
}

// The reads written FROM a record, by the key its own page reads it under.
// The generic edit form consults this, so an edit to any record kind reaches
// whatever is derived from it without every form naming them.
export function derivedRecordKeys(
  recordKey: string,
  recordId: string,
): QueryKey[] {
  return DERIVED_FROM_RECORD[recordKey]?.(recordId) ?? [];
}

// The lists a record is on, and a Live List checked against it: a filter
// judges the record's fields, so any write to them can move a membership.
// Every list read sits under ["lists"], which a list write invalidates whole.
export const recordListsKey = (recordType: string, recordId: string) =>
  [LISTS_KEY, "record", recordType, recordId] as const;

// A deal's COVERAGE is written from its stakeholder edges: the rail's seats,
// the committee map and the risk chips all read GET /deals/{id}/coverage, and
// every one of them is stale the moment a seat is added, re-roled or removed.
// Keyed per deal by the reader (dealCoverageKey); named here as the prefix,
// because a writer usually knows only that SOME deal's edges moved — a
// stakeholder is seated from the contact's page as readily as from the deal's.
export const DEAL_COVERAGE_KEY: QueryKey = ["deal-coverage"];

// The chance the forecast uses for each open stage. A stage's typed chance is
// one of its inputs, so every stage write makes it stale.
export const STAGE_CHANCES_KEY: QueryKey = ["forecast", "stage-chances"];

const DERIVED_FROM_RECORD: Record<string, (id: string) => QueryKey[]> = {
  deal: (id) => [
    DEAL_STATUS_KEY(id),
    recordListsKey("deal", id),
    ["deal-lines", id],
    ...dealBillingDependants(id),
  ],
  contact: (id) => [recordListsKey("contact", id)],
  company: (id) => [recordListsKey("company", id)],
  lead: (id) => [recordListsKey("lead", id)],
  // What goes stale is the deal and the contact the edge names. The edit form
  // knows only the edge, so prefixes cover them, as in `invalidateAfterEdge`.
  relationship: () => [
    DEAL_COVERAGE_KEY,
    ["contact360"],
    ["deal-status"],
    worklistKey,
  ],
  stage: () => [STAGE_CHANCES_KEY],
};

// What a logged activity makes stale: the record's timeline, or its task reads.
// A meeting also reaches each attendee's timeline, and their employer's through
// the employer walk. The form does not know those employers, so every company
// timeline is refreshed by prefix.
export function loggedActivityKeys(
  kind: string,
  entityType: EntityKind,
  entityId: string,
  attendeeIds: readonly string[] = [],
): QueryKey[] {
  return [
    ...(kind === "task"
      ? taskWriteKeys(entityType, entityId)
      : entityTimelineKeys(entityType, entityId)),
    ...attendeeTimelineKeys(attendeeIds),
  ];
}

// An attendee's timeline, and their employer's through the employer walk.
export function attendeeTimelineKeys(
  attendeeIds: readonly string[],
): QueryKey[] {
  return [
    ...attendeeIds.flatMap((id) => entityTimelineKeys("contact", id)),
    ...(attendeeIds.length > 0 ? EVERY_COMPANY_TIMELINE : []),
  ];
}

const EVERY_COMPANY_TIMELINE: QueryKey[] = [
  ["activities", "company"],
  ["company360"],
];

// An activity filed on a deal is filed on the deal's project too, and the
// writer knows the deal, not the project. The 360 key leads with the project
// id, so only the ["project"] prefix reaches it.
const EVERY_PROJECT_TIMELINE: QueryKey[] = [
  ["activities", "project"],
  ["project"],
];

export const TASK_QUEUE_KEY: QueryKey = ["tasks"];

export function taskWriteKeys(
  entityType: EntityKind,
  entityId: string,
): QueryKey[] {
  return [...entityTimelineKeys(entityType, entityId), TASK_QUEUE_KEY];
}

// Which cached reads carry a deal's project and its phase. A won deal moves
// its project into delivery in the same server write, so besides the project
// page and list, the company page — it embeds the account's projects with
// their phase — is stale the moment the advance returns. A deal names no
// contact of its own (the Deal schema carries company_id and project_id
// only), so there is no contact page to reach from here. Derived beside the
// timeline keys so the 360 keys keep one spelling.
export function dealWinKeys(
  deal: { project_id?: string | null; company_id?: string | null } | undefined,
): QueryKey[] {
  const keys: QueryKey[] = [["projects"]];
  if (deal?.project_id) {
    keys.push(["project", deal.project_id]);
  }
  if (deal?.company_id) {
    keys.push(COMPANY_360_KEY(deal.company_id));
  }
  return keys;
}

// ── Every timeline, not one record's ────────────────────────────────────────

// A change to who may read a MESSAGE reaches every record the message is filed
// against, and the client is not told which those are: the server names the
// activities a decision touched, and `Activity.links` is not on that answer —
// putting a record list on a privacy response for the sake of a cache is the
// wrong trade. So the reads that could be showing the old audience are found by
// their SHAPE instead of by their record.
//
// It is a wide invalidation and that is affordable here, not everywhere: an
// audience change is a deliberate, rare human act, and react-query refetches
// only the queries that are actually mounted — the rest are marked stale and
// re-read when something asks for them.
//
// The shapes are derived from the tables above rather than listed again, so a
// record kind that grows a timeline read joins this by being added there. A
// second list would go stale exactly the way the record-scoped invalidation it
// replaces did, and just as quietly.
const SHAPE_ID = "\u0000id";

// Every key shape that draws a message: the per-record timelines, the composite
// 360 payloads that carry their first page, the reads derived from a timeline,
// and the canonical email read itself — a drawer's thread-member page can carry
// a message the reader did not open and did not change.
function messageBearingShapes(): unknown[][] {
  const shapes: unknown[][] = [
    ["activities"],
    ["email-presentation"],
    ["transcript-read-latest"],
  ];
  for (const seed of Object.values(TIMELINE_SEED_KEYS)) {
    shapes.push(seed(SHAPE_ID) as unknown[]);
  }
  for (const derived of Object.values(DERIVED_FROM_TIMELINE)) {
    shapes.push(derived(SHAPE_ID) as unknown[]);
  }
  return shapes;
}

/**
 * Whether a cached read could be showing a message whose audience just changed.
 *
 * Matched as a PREFIX with the id position wild, so `["activities", …]` covers
 * every record's timeline while `["project", id, "360"]` covers the project
 * 360 payload without also matching `["project", id]` — the project record
 * itself, which carries no message and does not need re-reading.
 */
export function showsAMessage(query: { queryKey: QueryKey }): boolean {
  return messageBearingShapes().some((shape) =>
    matchesShape(query.queryKey as unknown[], shape, true),
  );
}

// One key against one shape, with the id position wild. `prefix` is what the
// two callers differ on: an audience change reaches anything drawn FROM a
// matching read, while a record's own read is that key and no longer one.
function matchesShape(
  key: readonly unknown[],
  shape: readonly unknown[],
  prefix: boolean,
): boolean {
  if (prefix ? key.length < shape.length : key.length !== shape.length) {
    return false;
  }
  return shape.every(
    (segment, at) => segment === SHAPE_ID || segment === key[at],
  );
}

// ── The record's own read ───────────────────────────────────────────────────

/** A project's own row, archived or not. Under the ["project", id] prefix, so
 *  a write to the project refreshes it with the 360. */
export const projectRowKey = (projectId: string) =>
  ["project", projectId, "row"] as const;

// The deal's record read. It is NOT in TIMELINE_SEED_KEYS because the deal's
// seed is the status card; what carries the
// deal's own fields is this.
const DEAL_RECORD_KEY = (id: string): QueryKey => ["deal", id];

/**
 * Whether a cached read IS a record — the one read that carries that record's
 * own fields and, for the three composite kinds, its open work and the first
 * page of its timeline.
 *
 * The data layer asks this to decide which reads are LIVE (FE-PARAM-5,
 * app/queryclient.ts): a record on screen re-reads itself, and everything else
 * is served from cache the way it always was.
 *
 * Composite records derive their shapes from TIMELINE_SEED_KEYS. The deal
 * adds its field read, its facts-only status read — the latter cannot ask a
 * model — and its outcome reviews. Matching exact shapes keeps unrelated
 * cached reads out.
 */
export function isRecordRead(key: QueryKey): boolean {
  const shapes = Object.values(TIMELINE_SEED_KEYS).map(
    (seed) => seed(SHAPE_ID) as unknown[],
  );
  shapes.push(DEAL_RECORD_KEY(SHAPE_ID) as unknown[]);
  shapes.push(DEAL_STATUS_KEY(SHAPE_ID) as unknown[]);
  // Live because it is READ AGAINST a live one: the deal record re-reads itself
  // every minute, and a reviews list that did not would leave the two halves of
  // one comparison on different clocks.
  shapes.push(dealOutcomeReviewsKey(SHAPE_ID) as unknown[]);
  // The row is what says a record was archived, and what says it was restored.
  // The 360 then only answers 404, so re-reading the 360 alone learns neither.
  shapes.push(
    ["contact", SHAPE_ID],
    ["company", SHAPE_ID],
    [...projectRowKey(SHAPE_ID)],
  );
  return shapes.some((shape) => matchesShape(key as unknown[], shape, false));
}

// Cache invalidation must not load the message renderer.
export function emailPresentationKey(activityId: string) {
  return ["email-presentation", activityId] as const;
}

/** The cache prefix of every read of the sender's own scheduled messages. */
export const SCHEDULED_SENDS_KEY = ["scheduled-sends"] as const;

/** The cache prefix every deal's watch card reads under. */
export const DEAL_COMMITMENTS_KEY = ["deal-commitments"] as const;

/** What a settled claim leaves stale: the contact's own page and a deal's watch
 *  card list the same open claims. Read by the single settle and the bulk one. */
export const CLAIM_SETTLED_KEYS: readonly QueryKey[] = [
  ["contact"],
  ["contact360"],
  DEAL_COMMITMENTS_KEY,
];

export const activityFollowUpsKey = (sourceId: string) =>
  ["activities", "followups", sourceId] as const;

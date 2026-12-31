// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Wire values turned into words, for every record page.
//
// Each map here shares one rule: the value arrives as an OPEN string even when
// the contract calls it an enum, so a value nobody mapped renders as its own
// words rather than vanishing or throwing. A role somebody typed is still a
// fact about that contact, and a signal kind added upstream must not make the
// tile disappear.
//
// The lookups are own-property checks, never a bare index. A wire value named
// `toString` or `constructor` finds something on Object's prototype, passes a
// truthy check, and renders as an empty badge — which reads exactly like a
// record with no role at all.

import type { components } from "../api/schema";
import { foldForMatch } from "../format/collate";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "./labelfor";

// What each signal kind is, in words.
const SIGNAL_KIND_LABELS = {
  stalled_deal: "signal.kind.stalled_deal",
  champion_left: "signal.kind.champion_left",
  reengagement: "signal.kind.reengagement",
  buying_intent: "signal.kind.buying_intent",
  risk: "signal.kind.risk",
  other: "signal.kind.other",
  contract_ended: "signal.kind.contract_ended",
  new_opportunity: "signal.kind.new_opportunity",
  commitment_made: "signal.kind.commitment_made",
  ghosted_thread: "signal.kind.ghosted_thread",
  project_gone_quiet: "signal.kind.project_gone_quiet",
  funding: "signal.kind.funding",
  leadership_change: "signal.kind.leadership_change",
  expansion: "signal.kind.expansion",
  product_launch: "signal.kind.product_launch",
  technical_change: "signal.kind.technical_change",
} satisfies Record<string, MessageKey>;

/** A kind the core names. The wire value is open: an extension brings its own. */
export type SignalKind = keyof typeof SIGNAL_KIND_LABELS;

/** signalKindLabel names a signal, degrading to its own words when unmapped. */
export function signalKindLabel(
  kind: string,
  t: (key: MessageKey) => string,
): string {
  const labels: Readonly<Record<string, MessageKey>> = SIGNAL_KIND_LABELS;
  const key = valueFor(labels, kind, undefined);
  if (key) return t(key);
  // An extension's kind reads `ext:<unit>:<kind>`; the unit prefix is plumbing.
  const name = kind.startsWith("ext:")
    ? kind.slice(kind.lastIndexOf(":") + 1)
    : kind;
  return name.replaceAll("_", " ");
}

// How serious a signal is, in the strip's own vocabulary of tones. `info` is
// deliberately untoned: a record whose worst news is a commitment somebody
// made is a record with no bad news — colouring that would cry wolf on every
// healthy record.
const SIGNAL_TONE: Record<string, "warning" | "danger" | undefined> = {
  info: undefined,
  warn: "warning",
  urgent: "danger",
};

/** signalTone colours a signal by severity; an unknown severity is untoned. */
export function signalTone(severity: string): "warning" | "danger" | undefined {
  return Object.hasOwn(SIGNAL_TONE, severity)
    ? SIGNAL_TONE[severity]
    : undefined;
}

const SIGNAL_SEVERITY_LABELS: Readonly<Record<string, MessageKey>> = {
  warn: "signal.severity.warn",
  urgent: "signal.severity.urgent",
};

/** signalSeverityLabel says a severity in words; an ordinary or unknown one has none. */
export function signalSeverityLabel(
  severity: string,
  t: (key: MessageKey) => string,
): string | undefined {
  const key = valueFor(SIGNAL_SEVERITY_LABELS, severity, undefined);
  return key && t(key);
}

type ProjectStakeholderRole =
  components["schemas"]["SetProjectStakeholderRequest"]["role"];

// The roles a project seats beyond a deal's. The rest of the project request's
// roles are the deal vocabulary, so the contract types both maps.
type DeliveryRole =
  | "sponsor"
  | "project_lead"
  | "delivery_lead"
  | "subject_matter_expert";

// Typed from the project request, whose roles are the deal vocabulary plus
// the delivery roles: a role added to that request alone fails tsc here.
type DealRole = Exclude<ProjectStakeholderRole, DeliveryRole>;

// The deal-stakeholder roles worth a word. `role` is free text on the wire
// (the enum is an unminted contract extension, DEAL-EXT-5). A label stands
// alone, so it takes the sentence-case keys; `co.role.*` is the same word for
// the middle of a phrase ("Thiếu {role}").
const DEAL_ROLE_LABELS: Record<DealRole, MessageKey> = {
  champion: "co.roleLabel.champion",
  economic_buyer: "co.roleLabel.economic_buyer",
  blocker: "co.roleLabel.blocker",
  influencer: "co.roleLabel.influencer",
  user: "co.roleLabel.user",
};

// A role older records still carry. It is named when read and never offered.
// backend/gates/frontendvocabularymirrors_test.go holds both maps to the server's.
const LEGACY_DEAL_ROLE_LABELS: Readonly<Record<string, MessageKey>> = {
  decision_maker: "co.roleLabel.decision_maker",
};

/**
 * dealRoleLabel names a stakeholder's role on a deal, or "" for a typed role
 * outside the vocabulary. A typed "contact" means nothing to translate, so
 * callers leave the role out.
 *
 * It lives in the kit because a deal role is not a company's fact. The
 * contact page, the coverage card and the project sections name the same roles.
 */
export function dealRoleLabel(
  role: string,
  t: (key: MessageKey) => string,
): string {
  const stored = role.trim().toLowerCase();
  const labels: Readonly<Record<string, MessageKey>> = DEAL_ROLE_LABELS;
  const key = Object.hasOwn(labels, stored)
    ? labels[stored]
    : Object.hasOwn(LEGACY_DEAL_ROLE_LABELS, stored)
      ? LEGACY_DEAL_ROLE_LABELS[stored]
      : undefined;
  return key ? t(key) : "";
}

/** A role's words as a reader may type them: any case, any run of spaces. */
function roleWords(text: string): string {
  return foldForMatch(text.normalize("NFC").trim().replace(/\s+/gu, " "));
}

/** The role keys a reader's words may name, and the words each one shows as. */
export type RoleVocabulary = Readonly<{
  keys: readonly string[];
  label: (role: string, t: (key: MessageKey) => string) => string;
}>;

/**
 * The key of the `offered` or `vocabulary` role that `text` spells by label or
 * key, else `text` trimmed. `offered` goes first, so an untouched save keeps it.
 */
export function roleFromTyped(
  text: string,
  t: (key: MessageKey) => string,
  vocabulary: RoleVocabulary,
  offered: readonly string[] = [],
): string {
  const typed = roleWords(text);
  const known = [...offered, ...vocabulary.keys];
  // An offered role outside the vocabulary has no label, so its key's words
  // stand in for it. The reader typed them back from the open form.
  const role = known.find((candidate) =>
    [vocabulary.label(candidate, t), candidate, candidate.replace(/_/g, " ")]
      .filter(Boolean)
      .some((words) => roleWords(words) === typed),
  );
  return role ?? text.trim();
}

// Keyed by the request's own role, so tsc fails when the contract adds or drops
// one. The deal roles keep their labels: one word names a champion on both.
const PROJECT_ROLE_LABELS: Record<ProjectStakeholderRole, MessageKey> = {
  ...DEAL_ROLE_LABELS,
  sponsor: "project.role.sponsor",
  project_lead: "project.role.project_lead",
  delivery_lead: "project.role.delivery_lead",
  subject_matter_expert: "project.role.subject_matter_expert",
};

/**
 * projectRoleLabel names a stakeholder's seat on a project.
 *
 * The project vocabulary is the deal one plus the delivery roles. The card that
 * draws a seat and the dialog that offers one share this list. A typed role
 * outside both gets "", as in dealRoleLabel.
 */
export function projectRoleLabel(
  role: string,
  t: (key: MessageKey) => string,
): string {
  const stored = role.trim().toLowerCase();
  const labels: Readonly<Record<string, MessageKey>> = PROJECT_ROLE_LABELS;
  const key = Object.hasOwn(labels, stored) ? labels[stored] : undefined;
  return key ? t(key) : dealRoleLabel(stored, t);
}

/** Whether `value` names a seat the project stakeholder request accepts. */
export function isProjectStakeholderRole(
  value: string,
): value is ProjectStakeholderRole {
  return Object.hasOwn(PROJECT_ROLE_LABELS, value);
}

/** The project seats, in the order this map lists them. */
export const PROJECT_STAKEHOLDER_ROLES: readonly ProjectStakeholderRole[] =
  Object.keys(PROJECT_ROLE_LABELS).filter(isProjectStakeholderRole);

type BillingContactRole = components["schemas"]["BillingContactRole"];

// A billing contact's capacities, in the order an invoice moves through them:
// addressed to somebody, approved by somebody, then paid by somebody.
const BILLING_ROLE_LABELS: Record<BillingContactRole, MessageKey> = {
  recipient: "billing.role.recipient",
  approver: "billing.role.approver",
  accounts_payable: "billing.role.accountsPayable",
};

/** billingRoleLabel names the capacity a billing contact holds. */
export function billingRoleLabel(
  role: string,
  t: (key: MessageKey) => string,
): string {
  const labels: Readonly<Record<string, MessageKey>> = BILLING_ROLE_LABELS;
  const key = Object.hasOwn(labels, role) ? labels[role] : undefined;
  return key ? t(key) : role;
}

/** Whether `value` names a capacity the billing contact contract accepts. */
export function isBillingContactRole(
  value: string,
): value is BillingContactRole {
  return Object.hasOwn(BILLING_ROLE_LABELS, value);
}

/** The billing capacities a form offers, in the order this map lists them. */
export const BILLING_CONTACT_ROLES: readonly BillingContactRole[] =
  Object.keys(BILLING_ROLE_LABELS).filter(isBillingContactRole);

export const DEAL_ROLES: RoleVocabulary = {
  keys: Object.keys(DEAL_ROLE_LABELS),
  label: dealRoleLabel,
};

export const PROJECT_ROLES: RoleVocabulary = {
  keys: PROJECT_STAKEHOLDER_ROLES,
  label: projectRoleLabel,
};

export const BILLING_ROLES: RoleVocabulary = {
  keys: BILLING_CONTACT_ROLES,
  label: billingRoleLabel,
};

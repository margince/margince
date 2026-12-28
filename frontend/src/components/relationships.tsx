// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { type ReactNode, useCallback, useId, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button, Field, Modal, TextInput } from "../design-system/atoms";
import { DateInput, type ISODate } from "../design-system/dateinput";
import { DialogCancel } from "../design-system/dialogcancel";
import { Heading } from "../design-system/heading";
import { RecordPicker } from "../design-system/recordpicker";
import { Select } from "../design-system/select";
import { dealStatusLabel } from "../format/dealstatus";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { useEmploymentZone } from "../lib/employmentcurrency";
import { currentEmployerCompanyIds } from "../lib/employmentpages";
import { isOption } from "../lib/options";
import { ProblemError, unwrap } from "../lib/problem";
import {
  BILLING_ROLES,
  DEAL_ROLES,
  dealRoleLabel,
  PROJECT_ROLES,
  type RoleVocabulary,
  roleFromTyped,
} from "../lib/recordlabels";
import {
  type Candidate,
  searchByEntity,
  searchContactCandidates,
} from "../lib/relationshipcandidates";
import { KIND_LABELS } from "../lib/relationshipkinds";
import { SEARCH_HIT_KIND_KEY } from "../lib/searchkinds";
import type { CreateField } from "./create";
import { companyReferenceQuery } from "./entityref.queries";
import "../design-system/querystates.css";
import { ErrorLine } from "../design-system/errorline";
import { refuseUnreadableField } from "../design-system/formvalidity";
import { labelFor } from "../lib/labelfor";
import {
  anchoredOnPick,
  type EdgeOption,
  edgeOptions,
  endpointBody,
  invalidateAfterEdge,
  noKindFor,
  scopeCopy,
  scopeQuery,
} from "./relationships.edges";

// The Relationships tab (P-5): the one surface a contact/company 360 renders
// its relationship edges through (employment, deal stakeholder, partner-of,
// referred-by, co-sell-with). There is no GET /relationships/{id} in the
// contract — every row is hydrated straight off the list read, so edit and
// remove both act on the row already in hand rather than a re-fetch.

export {
  counterpartyRef,
  dateRange,
  type EdgeOption,
  edgeOptions,
  endpointBody,
  fetchRelationships,
  invalidateAfterEdge,
  kindLabelFor,
  scopeCopy,
  scopeQueryKey,
  useAddableEdges,
} from "./relationships.edges";

export type Relationship = components["schemas"]["Relationship"];

export type CreateRelationshipRequest =
  components["schemas"]["CreateRelationshipRequest"];

// Which 360 this tab is rendered from — fixes which side of the edge is
// "this record" and which is the picked "other side".
//
// A deal is a scope of its own, so its stakeholders are added from the deal
// page. `GET /relationships` filters on deal_id for this reading.
export type RelationshipScope =
  | { contact_id: string }
  | { company_id: string }
  | { deal_id: string };

// What this FORM may create, which is narrower than what it may show: the
// contract's create body omits project_company, so the type follows it and a
// picker offering the kind would not compile.
export type CreatableRelationshipKind = CreateRelationshipRequest["kind"];

// A role these kinds hold is shown in the reader's words and sent as its key.
// Any other edge's role is free text, such as a job title.
const ROLE_VOCABULARY: Partial<Record<Relationship["kind"], RoleVocabulary>> = {
  deal_stakeholder: DEAL_ROLES,
  project_stakeholder: PROJECT_ROLES,
  billing_contact: BILLING_ROLES,
};

// The sentence that confirms a pick, one per kind. Each kind's word takes its
// own article and case, so one template with the kind spliced in cannot read.
const ADD_SENTENCE: Record<CreatableRelationshipKind, MessageKey> = {
  employment: "rel.addConfirm.employment",
  deal_stakeholder: "rel.addConfirm.dealStakeholder",
  project_stakeholder: "rel.addConfirm.projectStakeholder",
  partner_of: "rel.addConfirm.partnerOf",
  referred_by: "rel.addConfirm.referredBy",
  co_sell_with: "rel.addConfirm.coSellWith",
  works_with: "rel.addConfirm.worksWith",
  billing_contact: "rel.addConfirm.billingContact",
};

export function roleShown(
  rel: Pick<Relationship, "kind" | "role">,
  t: (key: MessageKey) => string,
): string {
  if (!rel.role) {
    return "";
  }
  const vocabulary = ROLE_VOCABULARY[rel.kind];
  return vocabulary ? vocabulary.label(rel.role, t) : rel.role;
}

/**
 * The role an edit form opens with. A typed role has no label but is the
 * editor's own text, so it opens as stored, with spaces for underscores.
 */
export function roleEditable(
  rel: Pick<Relationship, "kind" | "role">,
  t: (key: MessageKey) => string,
): string {
  return roleShown(rel, t) || (rel.role ?? "").replace(/_/g, " ");
}

/** The role a form sends for `typed`; `offered` holds the role it opened with. */
export function roleSent(
  kind: Relationship["kind"],
  typed: string,
  t: (key: MessageKey) => string,
  offered: readonly string[] = [],
): string {
  const vocabulary = ROLE_VOCABULARY[kind];
  return vocabulary
    ? roleFromTyped(typed, t, vocabulary, offered)
    : typed.trim();
}

// The kinds the form chooses between. With one, it draws no kind picker, which
// would ask a question with one answer.
function formEdges(
  scope: RelationshipScope,
  only: CreatableRelationshipKind | undefined,
  edges: readonly EdgeOption[] = edgeOptions(scope),
): readonly EdgeOption[] {
  return only ? edges.filter((option) => option.kind === only) : edges;
}

// The server refuses an edge that hangs on a record the reader may not change,
// so such a row says so before it is picked.
function pickRefusal(
  option: EdgeOption,
  candidate: Candidate,
  t: (key: MessageKey) => string,
): string | undefined {
  if (candidate.writable === true || !anchoredOnPick(option)) {
    return undefined;
  }
  return t(
    option.entity === "contact"
      ? "contact.attachRefused"
      : "record.attachRefused",
  );
}

async function withCompanyCaption(
  client: QueryClient,
  candidate: Candidate,
  failedName: string,
): Promise<Candidate> {
  if (!candidate.companyId) return candidate;
  try {
    const reference = await client.fetchQuery(
      companyReferenceQuery(candidate.companyId),
    );
    return { ...candidate, detail: reference?.name ?? undefined };
  } catch {
    // Company captions must not withhold readable deal choices.
    return { ...candidate, detail: failedName };
  }
}

export function AddRelationshipAction({
  scope,
  refusedReasonId,
  only,
  edges,
  variant,
  seatRole,
  describedBy,
  icon,
  dealCompany,
  seated,
}: Readonly<{
  scope: RelationshipScope;
  // The id of the anchor page's sentence about why its record takes no
  // changes. An edge is written through the anchor's own write gate on the
  // server, so a deal this caller cannot write takes no stakeholder from them.
  refusedReasonId?: string;
  // ONE edge and the word for it, when the surface offering this verb is about
  // that edge alone. A contact's Deals tab is exactly that: the reader is there
  // to seat this contact on a deal, and a kind selector offering "employment"
  // beside it would ask them to answer a question the tab already answered.
  // The scope, picker, write and invalidation stay those of the relationships tab.
  only?: { kind: CreatableRelationshipKind; label: MessageKey };
  // The edges this reader may add (useAddableEdges); every edge of the scope
  // where the caller has already settled that.
  edges?: readonly EdgeOption[];
  // "link" when the verb is a card's one link rather than a button.
  variant?: "link";
  // The role key the form opens with, for a verb offered for one missing seat.
  seatRole?: string;
  // The id of the words that say which seat this verb fills.
  describedBy?: string;
  icon?: ReactNode;
  dealCompany?: string | null;
  seated?: readonly string[];
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const employmentZone = useEmploymentZone();
  const headingId = useId();
  const options = formEdges(scope, only?.kind, edges);
  const defaultOption = options[0] ?? noKindFor(only?.kind);
  const addLabel = only?.label ?? scopeCopy(scope).add;
  const [open, setOpen] = useState(false);
  const [pickedKind, setKind] = useState<CreatableRelationshipKind>(
    defaultOption.kind,
  );
  // The endpoint and the kind come from one option, so an edge the reader may
  // no longer add never pairs its kind with another's endpoint.
  const endpoint = options.find((o) => o.kind === pickedKind) ?? defaultOption;
  const { kind, entity } = endpoint;
  // Until the reader types, the offered seat shows in their words and is sent
  // as its key, the spelling the coverage rules count.
  const [typedRole, setTypedRole] = useState<string | null>(null);
  const seatLabel = seatRole ? dealRoleLabel(seatRole, t) : "";
  const role = typedRole ?? seatLabel;
  const sentRole =
    typedRole === null
      ? (seatRole ?? "")
      : roleSent(kind, typedRole, t, seatRole ? [seatRole] : []);
  const [startedAt, setStartedAt] = useState<ISODate | "">("");
  const [target, setTarget] = useState<Candidate | null>(null);

  const contactId = "contact_id" in scope ? scope.contact_id : undefined;
  const employerUnavailableMessage = t("rel.employerUnavailable");
  const nameLoadFailed = t("ref.nameLoadFailed");
  const preferredCompany = entity === "contact" ? dealCompany : undefined;
  const searchTargets = useCallback(
    async (query: string): Promise<Candidate[]> => {
      if (preferredCompany) {
        return searchUnseatedContacts(query, preferredCompany, seated);
      }
      let companyIds: string[] = [];
      if (entity === "deal" && contactId) {
        let employers: string[] | undefined;
        try {
          employers = await currentEmployerCompanyIds(
            queryClient,
            contactId,
            employmentZone,
          );
        } catch {
          employers = undefined;
        }
        if (employers === undefined && !query.trim())
          throw new ProblemError({ detail: employerUnavailableMessage });
        companyIds = employers ?? [];
      }
      const candidates = await searchByEntity(entity, query, companyIds);
      if (entity !== "deal") return candidates;
      return Promise.all(
        candidates.map(async (candidate) => {
          const named = await withCompanyCaption(
            queryClient,
            candidate,
            nameLoadFailed,
          );
          const status =
            candidate.dealStatus && candidate.dealStatus !== "open"
              ? dealStatusLabel(candidate.dealStatus)
              : undefined;
          return status
            ? {
                ...named,
                detail: [named.detail, t(status)].filter(Boolean).join(" · "),
              }
            : named;
        }),
      );
    },
    [
      contactId,
      preferredCompany,
      seated,
      employmentZone,
      entity,
      queryClient,
      nameLoadFailed,
      employerUnavailableMessage,
      t,
    ],
  );

  // EVERY answer the form holds arrives as the mutation's variable, not through
  // this closure: react-query re-arms a mutation's options in a passive effect,
  // so a submit landing between the commit that enables the button and that
  // effect runs the previous render's function. The target alone used to travel,
  // which left the kind, the role and the start date one render behind — a write
  // stating choices nobody had made yet.
  const mutation = useMutation({
    mutationFn: async (chosen: {
      target: Candidate;
      kind: CreatableRelationshipKind;
      field: EdgeOption["field"];
      role: string;
      startedAt: string;
    }) => {
      const body: CreateRelationshipRequest = {
        kind: chosen.kind,
        role: chosen.role.trim() || undefined,
        started_at: chosen.startedAt || undefined,
        source: "manual",
        // Not sent at all. This form offers every relationship kind and no
        // primary control, so `false` here was a literal rather than anybody's
        // decision — and for an employment it silently blocked the server's own
        // rule that a contact's only current job is their current primary one.
        ...scopeQuery(scope),
        ...endpointBody(chosen.field, chosen.target.id),
      };
      return unwrap(await api.POST("/relationships", { body }));
    },
    onSuccess: (created) => {
      invalidateAfterEdge(queryClient, created.deal_id != null);
      close();
    },
  });

  // Switching kind can switch the target entity (company→deal→contact), so any
  // pending pick and search results from the old entity must clear.
  function selectKind(next: CreatableRelationshipKind) {
    setKind(next);
    setTarget(null);
  }

  function close() {
    setOpen(false);
    setKind(defaultOption.kind);
    setTypedRole(null);
    setStartedAt("");
    setTarget(null);
    mutation.reset();
  }

  return (
    <>
      <Button
        variant={variant}
        reasonId={refusedReasonId}
        aria-describedby={describedBy}
        onClick={() => setOpen(true)}
        data-testid="add-relationship"
      >
        {icon}
        {t(addLabel)}
      </Button>
      <Modal open={open} onClose={close} labelledBy={headingId} intent="form">
        <Heading size="large" id={headingId} className="t-h2 modal-title">
          {t(addLabel)}
        </Heading>
        <div className="form-stack">
          {options.length > 1 && (
            <Field label={t("rel.kind")}>
              {(control) => (
                <Select
                  {...control}
                  value={kind}
                  onChange={(value) => {
                    const kinds = options.map((o) => o.kind);
                    if (isOption(value, kinds)) selectKind(value);
                  }}
                  options={options.map((option) => ({
                    value: option.kind,
                    label: t(labelFor(KIND_LABELS, option.kind)),
                  }))}
                />
              )}
            </Field>
          )}
          {/* The counterparty comes before Role and Started: a reader picks
              WHAT they are linking to before describing the edge, and the
              label names the kind being searched rather than a generic
              "other side", reusing the same singular each search result
              screen already carries for its own kind. */}
          <Field label={t(SEARCH_HIT_KIND_KEY[entity])} required>
            {(control) => (
              <RecordPicker
                {...control}
                key={kind}
                placeholder={t("merge.searchPlaceholder")}
                searchTargets={searchTargets}
                searchOnFocus={
                  entity === "deal" || (entity === "contact" && !!dealCompany)
                }
                unavailableReason={(candidate) =>
                  pickRefusal(endpoint, candidate, t)
                }
                selected={target}
                onPick={setTarget}
                onSearchChange={() => setTarget(null)}
                disabled={mutation.isPending}
              />
            )}
          </Field>
          <Field label={t("rel.role")}>
            {(control) => (
              <TextInput
                {...control}
                value={role}
                onChange={(event) => setTypedRole(event.target.value)}
              />
            )}
          </Field>
          <Field label={t("rel.startedAt")}>
            {(control) => (
              <DateInput
                {...control}
                value={startedAt}
                onChange={(event) => setStartedAt(event.target.value)}
              />
            )}
          </Field>
          {target && (
            <p>{t(labelFor(ADD_SENTENCE, kind), { target: target.name })}</p>
          )}
          <ErrorLine error={mutation.error} />
        </div>
        <div className="actions">
          <DialogCancel onClose={close} disabled={mutation.isPending}>
            {t("create.cancel")}
          </DialogCancel>
          <Button
            variant="primary"
            disabled={!target || mutation.isPending}
            onClick={(event) => {
              if (target && !refuseUnreadableField(event.currentTarget)) {
                mutation.mutate({
                  target,
                  kind,
                  field: endpoint.field,
                  role: sentRole,
                  startedAt,
                });
              }
            }}
            data-testid="add-relationship-submit"
          >
            {t("create.save")}
          </Button>
        </div>
      </Modal>
    </>
  );
}

export const relationshipEditFields: CreateField[] = [
  { key: "role", label: "rel.role" },
  { key: "started_at", label: "rel.startedAt", type: "date" },
  { key: "ended_at", label: "rel.endedAt", type: "date" },
];

// The backend applies update fields via coalesce($n, col), so null keeps the
// stored value and an emptied field stays as it was. `orNull` keeps "" off the wire.
export function orNull(value: unknown): string | null {
  const text = typeof value === "string" ? value.trim() : "";
  return text.length > 0 ? text : null;
}

async function searchUnseatedContacts(
  query: string,
  dealCompany: string,
  seated?: readonly string[],
) {
  const [own, all] = await Promise.all([
    searchContactCandidates(query, dealCompany),
    query.trim() ? searchContactCandidates(query) : [],
  ]);
  const skip = new Set(query.trim() ? [] : seated);
  return [...own, ...all].filter((contact) => {
    if (skip.has(contact.id)) return false;
    skip.add(contact.id);
    return true;
  });
}

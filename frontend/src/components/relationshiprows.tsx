// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The relationship edges of one record, as a panel and as the rows inside it.
//
// Apart from relationships.tsx (the add form) and relationships.edges.tsx (the
// scope vocabulary), because the deal draws its own panel around these rows.
// The import runs one way, rows to relationships, so the add verb and the row
// verbs agree on what a scope is.

import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Badge, Button, EmptyState } from "../design-system/atoms";
import { DataTable, type DataTableColumn } from "../design-system/datatable";
import { type Fact, FactList } from "../design-system/factlist";
import { Panel, PanelBody, PanelRow } from "../design-system/panel";
import { QueryGate } from "../design-system/querystates";
import { useLocale, useT } from "../i18n";
import { useCanWrite } from "../lib/capability";
import { useEmploymentZone } from "../lib/employmentcurrency";
import { useViewerZone } from "../lib/viewerzone";
import "../design-system/querystates.css";
import { EntityRef } from "./entityref";
import "./relationshiprows.css";
import {
  AddRelationshipAction,
  counterpartyRef,
  dateRange,
  fetchRelationships,
  kindLabelFor,
  type Relationship,
  type RelationshipScope,
  roleShown,
  scopeCopy,
  scopeQueryKey,
} from "./relationships";
import { dateRangeParts, RANGE_DASH } from "./relationships.edges";
import {
  EditRelationshipAction,
  useRelationshipRemoval,
} from "./relationshipverbs";

// Each date is held whole, since an ISO date breaks at its hyphens, so the
// range breaks only after its dash.
export function DateRangeText({
  start,
  end,
}: Readonly<{ start: string; end: string }>) {
  if (!start || !end) {
    return start || end ? (
      <span className="relationshiprows-date">{start || end}</span>
    ) : null;
  }
  return (
    <>
      <span className="relationshiprows-date">{`${start} ${RANGE_DASH}`}</span>{" "}
      <span className="relationshiprows-date">{end}</span>
    </>
  );
}

/**
 * RelationshipsTab is the edges of one record, as a panel that names itself.
 *
 * The panel and the rows are separable because the deal draws its own panel:
 * its committee card puts the coverage map above these rows and an engagement
 * cell beside them (deal360/dealcommitteecard.tsx), and there is exactly one writer
 * for create, edit and remove whichever panel the rows stand in.
 */
export function RelationshipsTab({
  scope,
  offered = true,
  refusedReasonId,
}: Readonly<{
  scope: RelationshipScope;
  // False for a reader who may not change the anchor record, whose page says
  // so: the edges stay and no verb is drawn. An archived anchor keeps its
  // verbs, refused by the sentence below.
  offered?: boolean;
  // See AddRelationshipAction: the anchor page's one read-only sentence,
  // which every write here points at when the anchor refuses changes.
  refusedReasonId?: string;
}>) {
  const t = useT();
  const copy = scopeCopy(scope);
  const canCreate = useCanWrite("relationship", "create");
  return (
    <Panel
      title={t(copy.title)}
      titleAction={
        offered && canCreate ? (
          <AddRelationshipAction
            scope={scope}
            refusedReasonId={refusedReasonId}
          />
        ) : undefined
      }
    >
      <PanelBody>
        <RelationshipRows
          scope={scope}
          offered={offered}
          refusedReasonId={refusedReasonId}
        />
      </PanelBody>
    </Panel>
  );
}

/**
 * RelationshipRows is the edges themselves, with no panel around them: the
 * read, the row verbs and the two-step remove.
 *
 * `extra` is one more label→value the generic edge cannot know, drawn after the
 * counterparty: the deal knows which stakeholders have answered. It rides these
 * rows rather than standing as a second list beside them, because a reader
 * comparing "who is on this" against "who has replied" across two lists is
 * doing the join the page should have done.
 *
 * `stacked` is the same rows in the other shape of box, the way
 * `EmailReference` takes its own: label left and value right, each edge under
 * the last, for a narrow column. A four-column table in a half-width panel ran
 * its verbs off the right edge — the controls were there and unreachable. This
 * is a prop rather than a second component because a second one would be a
 * second writer the day either grew a verb.
 */
export function RelationshipRows({
  scope,
  offered = true,
  refusedReasonId,
  extra,
  stacked,
}: Readonly<{
  scope: RelationshipScope;
  // As on RelationshipsTab.
  offered?: boolean;
  refusedReasonId?: string;
  extra?: {
    label: string;
    render: (rel: Relationship) => ReactNode;
  };
  stacked?: boolean;
}>) {
  const t = useT();
  const copy = scopeCopy(scope);
  const { locale } = useLocale();
  const zone = useViewerZone();
  const employmentZone = useEmploymentZone();
  const datesOf = (rel: Relationship) =>
    dateRange(rel, t, locale, zone, employmentZone);
  // The object half of each verb's gate, asked as the server asks it
  // (relationship:create on an add, :update on an edit, :delete on a
  // removal). A verb the role holds no grant for is withheld outright — there
  // is no fact about the record to report — where an archived anchor keeps
  // the verb and says why.
  const canUpdate = useCanWrite("relationship", "update") && offered;
  // The server answers per edge, by the rule the archive itself applies.
  const mayRemove = (rel: Relationship) => offered && rel.can_archive === true;
  const query = useQuery({
    queryKey: scopeQueryKey(scope),
    queryFn: () => fetchRelationships(scope),
  });

  // Remove is a hard step with no restore, so it always asks first.
  const removal = useRelationshipRemoval(scope);

  // The same facts the table draws as columns, as label→value pairs for the
  // stacked shape. Built from one list so a column added to the table is a row
  // here rather than a fact one shape quietly stopped showing. An absent value
  // still prints its row: a stakeholder with no role recorded is a fact about
  // the deal, and dropping the row would read as a contact with no role to give.
  const factsFor = (rel: Relationship): Fact[] => {
    const ref = counterpartyRef(rel, scope);
    return [
      ...(copy.singleKind
        ? []
        : [
            {
              key: "kind",
              term: t("rel.kind"),
              value: <Badge>{t(kindLabelFor(rel, scope))}</Badge>,
            },
          ]),
      {
        key: "role",
        term: t("rel.role"),
        value: roleShown(rel, t) || "—",
      },
      {
        key: "counterparty",
        term: t("rel.counterparty"),
        value: ref ? <EntityRef kind={ref.kind} id={ref.id} /> : "—",
      },
      ...(extra
        ? [{ key: "extra", term: extra.label, value: extra.render(rel) }]
        : []),
      { key: "dates", term: t("rel.dates"), value: datesOf(rel) },
    ];
  };

  // ONE spelling of this edge's verbs, for both shapes of row: the table's
  // trailing cell and the stacked block's foot. Two copies would be two
  // versions of a hard DELETE the day either one is touched.
  const hasVerbs = (rel: Relationship) => canUpdate || mayRemove(rel);
  const verbsFor = (rel: Relationship) => (hasVerbs(rel) ? verbBar(rel) : null);
  const verbBar = (rel: Relationship) => (
    <div
      className={
        stacked
          ? "relationshiprows-verbs relationshiprows-verbs-stacked"
          : "relationshiprows-verbs"
      }
    >
      {canUpdate && (
        <EditRelationshipAction
          rel={rel}
          scope={scope}
          refusedReasonId={refusedReasonId}
        />
      )}
      {mayRemove(rel) && (
        <Button
          variant="danger"
          reasonId={refusedReasonId}
          onClick={() => removal.ask(rel)}
          data-testid="remove-relationship"
        >
          {t("rel.remove")}
        </Button>
      )}
    </div>
  );

  // The table's columns, named once outside the render callback: built inline,
  // the callback carried every column's own branching as well as the choice of
  // shape, and read as one function doing two jobs.
  const columns: DataTableColumn<Relationship>[] = [
    ...(copy.singleKind
      ? []
      : [
          {
            key: "kind",
            header: t("rel.kind"),
            render: (rel: Relationship) => (
              <Badge>{t(kindLabelFor(rel, scope))}</Badge>
            ),
          },
        ]),
    {
      key: "role",
      header: t("rel.role"),
      render: (rel: Relationship) => roleShown(rel, t),
    },
    {
      key: "counterparty",
      header: t("rel.counterparty"),
      fold: "title",
      render: (rel: Relationship) => {
        const ref = counterpartyRef(rel, scope);
        return ref ? <EntityRef kind={ref.kind} id={ref.id} /> : <span>—</span>;
      },
    },
    ...(extra
      ? [
          {
            key: "extra",
            header: extra.label,
            render: extra.render,
          },
        ]
      : []),
    {
      key: "dates",
      header: t("rel.dates"),
      render: (rel: Relationship) => (
        <DateRangeText
          {...dateRangeParts(rel, t, locale, zone, employmentZone)}
        />
      ),
    },
  ];
  const actions: DataTableColumn<Relationship> = {
    key: "actions",
    header: t("table.actions"),
    headerHidden: true,
    fold: "end",
    render: verbsFor,
  };

  return (
    <>
      <QueryGate query={query} pendingLabel={t(copy.title)}>
        {(rows) => {
          if (rows.length === 0) {
            // Stacked rows are panel-level children, so the sentence that
            // stands where they would stand needs the body's padding that they
            // deliberately escape.
            return stacked ? (
              <PanelBody>
                <EmptyState>{t(copy.empty)}</EmptyState>
              </PanelBody>
            ) : (
              <EmptyState>{t(copy.empty)}</EmptyState>
            );
          }
          if (stacked) {
            return rows.map((rel) => (
              <PanelRow key={rel.id}>
                <FactList facts={factsFor(rel)} />
                {verbsFor(rel)}
              </PanelRow>
            ));
          }
          return (
            <DataTable
              fold
              label={t(copy.title)}
              columns={rows.some(hasVerbs) ? [...columns, actions] : columns}
              rows={rows}
              rowKey={(rel) => rel.id}
            />
          );
        }}
      </QueryGate>
      {removal.dialog}
    </>
  );
}

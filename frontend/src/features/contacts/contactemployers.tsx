import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Panel, PanelBody } from "../../design-system/panel";
import type { RecordPickerCandidate } from "../../design-system/recordpicker";
import { SurfaceState } from "../../design-system/surfacestate";
import { stable } from "../../format/collate";
import { useT } from "../../i18n";
import { useCanWriteRecord } from "../../lib/capability";
import { refreshCompanyContacts } from "../../lib/companycontacts.keys";
import {
  stillHeld,
  today,
  useEmploymentZone,
} from "../../lib/employmentcurrency";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useAddEmployment } from "./addemploymentmodal";
import { BoughtMark, boughtFields } from "./boughtmarks";
import { EmploymentRow } from "./contactemploymentrow";
import {
  bodyState,
  type Contact360,
  useContactReadOnlyReason,
  withheldSections,
} from "./contactrail";
import {
  EmployerProposal,
  proposedEmployer,
  useEmployerProposal,
} from "./employerproposal";
import { EmploymentEdit } from "./employmentedit";
import {
  type EmploymentImport,
  ImportedEmploymentHistory,
  useEmploymentImport,
} from "./employmentimport";
import { useEmploymentPages } from "./employmentpages";
import { patchEmployment } from "./employmentpatch";

// --- Employers ---------------------------------------------------------

export type Employment = components["schemas"]["Contact360Employment"];
type CreateRelationshipRequest =
  components["schemas"]["CreateRelationshipRequest"];
type UpdateRelationshipRequest =
  components["schemas"]["UpdateRelationshipRequest"];

export async function searchCompanyCandidates(
  q: string,
): Promise<RecordPickerCandidate[]> {
  const data = unwrap(
    await api.GET("/companies", {
      params: { query: { q, limit: 10 } },
    }),
  );
  return data.data.map((company) => ({
    id: company.id,
    name: company.display_name,
  }));
}

// Refresh the record, paginated roles and brief together after any employment
// edit so the saved value and employer summary agree. The companies list
// counts each company's contacts, and a create and link adds a company to it.
// The track reads as a career, so each employer sits where its latest role
// ended. A role still held sorts above every ended one.
function lastHeldByCompany(
  roles: readonly Employment[],
  zone: string,
): Map<string, string> {
  const lastHeld = new Map<string, string>();
  for (const role of roles) {
    const held = stillHeld(role, zone)
      ? "\uffff"
      : (role.ended_at ?? role.started_at ?? "");
    const known = lastHeld.get(role.company_id);
    if (known === undefined || known < held)
      lastHeld.set(role.company_id, held);
  }
  return lastHeld;
}

export function useEmploymentActions(contactId: string) {
  const t = useT();
  const zone = useEmploymentZone();
  const queryClient = useQueryClient();
  // A job that starts, ends or changes moves its company's contact count,
  // roster and coverage. The keys are independent, so they refetch side by side.
  const invalidateWithCompany = async (companyId: string | undefined) => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["contact360", contactId] }),
      queryClient.invalidateQueries({
        queryKey: ["contactEmployments", contactId],
      }),
      queryClient.invalidateQueries({ queryKey: ["contactBrief", contactId] }),
      refreshCompanyContacts(queryClient, companyId),
    ]);
  };
  const invalidate = () => invalidateWithCompany(undefined);
  const create = useMutation({
    mutationFn: async (body: CreateRelationshipRequest) => {
      return unwrap(await api.POST("/relationships", { body }));
    },
    onSuccess: (saved) => invalidateWithCompany(saved.company_id ?? undefined),
  });
  const end = useMutation({
    mutationFn: (employment: Employment) =>
      patchEmployment(employment, contactId, { ended_at: today(zone) }, t),
    onSuccess: (_saved, employment) =>
      invalidateWithCompany(employment.company_id),
  });
  const update = useMutation({
    mutationFn: ({
      employment,
      body,
    }: {
      employment: Employment;
      body: UpdateRelationshipRequest;
    }) => patchEmployment(employment, contactId, body, t),
    onSuccess: (_saved, { employment }) =>
      invalidateWithCompany(employment.company_id),
  });
  const remove = useMutation({
    mutationFn: async (employment: Employment) => {
      unwrap(
        await api.DELETE("/relationships/{id}", {
          params: { path: { id: employment.relationship_id } },
        }),
      );
    },
    onSuccess: (_removed, employment) =>
      invalidateWithCompany(employment.company_id),
  });
  return { create, end, update, remove, invalidate, invalidateWithCompany };
}

export type EmploymentActions = ReturnType<typeof useEmploymentActions>;

// A reader who cannot edit the contact's own fields cannot edit where they work.
export function useCanEditEmployment(contact: Contact360["contact"]): boolean {
  const readOnlyReason = useContactReadOnlyReason(contact);
  return useCanWriteRecord("contact", contact) && !readOnlyReason;
}

// The panel's word while the bought episodes are unknown. A disabled read is
// pending but idle forever; one paused offline is still in flight.
function unreadImport(
  reading: EmploymentImport["reading"],
): "loading" | "failed" | undefined {
  if (reading.isLoadingError) return "failed";
  if (reading.isPending && reading.fetchStatus !== "idle") return "loading";
  return undefined;
}

// A contact can hold more than one employment edge at once, so this is a
// list rather than the single Details row it used to be. The current
// employer leads and carries an explicit marker: `is_current_primary` is
// the recorded fact, not something a reader should have to derive from
// whether `ended_at` happens to be blank — a rep who has to check dates to
// know which company to email has already lost the point of the marker.
export function Employers({ view }: Readonly<{ view: Contact360 }>) {
  const t = useT();
  const employmentZone = useEmploymentZone();
  const contact = view.contact;
  const readOnlyReason = useContactReadOnlyReason(contact);
  const canEdit = useCanEditEmployment(contact);
  const actions = useEmploymentActions(contact.id);
  const bought = boughtFields(contact);
  const more = useEmploymentPages(view);
  const allEmployments = [
    ...new Map(
      [
        ...(more.data?.pages.flatMap((page) => page.roles) ?? []),
        ...(view.employments?.data ?? []),
      ].map((role) => [role.relationship_id, role]),
    ).values(),
  ];
  const proposal = useEmployerProposal(contact.id, actions.invalidate);
  // The row being edited, kept after the dialog closes so it still has an
  // employment to draw while it animates out. `editingOpen` is what is open,
  // and `seq` rides in the key below so every press opens a dialog seeded
  // afresh from the row — the reset the old unmount gave for free.
  const [editing, setEditing] = useState<Readonly<{
    row: Employment;
    seq: number;
  }> | null>(null);
  const [editingOpen, setEditingOpen] = useState(false);
  const [removing, setRemoving] = useState<Employment | null>(null);
  const primaryCompany = allEmployments.find(
    (e) => e.is_current_primary && stillHeld(e, employmentZone),
  )?.company_id;
  // A contact who still works somewhere and has no primary employer is a
  // DELIBERATE gap, not a missing value: a human cleared the flag, or their
  // primary was retired while two others remained and the store refuses to
  // choose between them on somebody's behalf. Left unsaid it reaches the page
  // as a list with no "current" marker on it, which reads as a bug.
  //
  // Not the empty state — the list is not empty — and not a warning, because
  // nothing is wrong. A prompt, and the hook the row's own edit offers.
  const noPrimaryEmployer =
    primaryCompany === undefined &&
    allEmployments.some((row) => stillHeld(row, employmentZone));
  const lastHeld = lastHeldByCompany(allEmployments, employmentZone);
  const employments = [...allEmployments].sort(
    (a, b) =>
      Number(b.company_id === primaryCompany) -
        Number(a.company_id === primaryCompany) ||
      stable(
        lastHeld.get(b.company_id) ?? "",
        lastHeld.get(a.company_id) ?? "",
      ) ||
      stable(a.company_id, b.company_id) ||
      // Within one company a role still held leads, dated or not: the first
      // row's badge stands for the company.
      Number(stillHeld(b, employmentZone)) -
        Number(stillHeld(a, employmentZone)) ||
      stable(b.started_at ?? "", a.started_at ?? ""),
  );
  const adding = useAddEmployment(contact.id, actions.create, employments);
  const proposed = proposedEmployer(view, employments, employmentZone);
  const withheld = withheldSections(view).employments;
  const importView = {
    ...view,
    employments: { data: employments, page: { has_more: false } },
  };
  const imported = useEmploymentImport(importView, !withheld);
  const importState =
    !withheld && employments.length === 0
      ? unreadImport(imported.reading)
      : undefined;
  return (
    <Panel
      title={t("contact.rail.employmentTitle")}
      titleAction={
        canEdit ? (
          <Button variant="ghost" onClick={() => adding.open()}>
            {t("contact.rail.addEmployment")}
          </Button>
        ) : undefined
      }
    >
      {proposed && (
        <PanelBody>
          <EmployerProposal
            fact={proposed}
            verbs={proposal}
            canEdit={canEdit}
            onLink={(company) =>
              adding.open({
                term: proposed.value,
                company,
                onLinked: () => proposal.confirm(proposed),
              })
            }
          />
        </PanelBody>
      )}
      <PanelBody>
        <ErrorLine error={proposal.verdict.error} />
        <SurfaceState
          loadingLabel={t(
            importState
              ? "employment.importLoading"
              : "contact.rail.employmentTitle",
          )}
          state={
            importState ??
            bodyState(
              withheld,
              employments.length + imported.outstanding.length,
            )
          }
          detail={{ onRetry: () => imported.reading.refetch() }}
          emptyLabel={t("contact.rail.noEmployment")}
        >
          {employments.map((employment, index) => (
            <EmploymentRow
              key={employment.relationship_id}
              showCompany={
                index === 0 ||
                employments[index - 1]?.company_id !== employment.company_id
              }
              employment={employment}
              mark={
                <BoughtMark
                  bought={bought.get(
                    `employment:${employment.relationship_id}`,
                  )}
                  subject={employment.company_name ?? ""}
                />
              }
              // The title the contact's own record carries stands in for a
              // role not yet written on the current employment: the same fact
              // the header shows under the name, offered here where a reader
              // can confirm it as the role at THIS company. `stillHeld`
              // rather than the raw `is_current_primary` flag, so this
              // matches exactly the row the "current" badge below marks:
              // a former job whose flag was never cleared gets neither, and
              // only the primary one: the title is contact-wide, and offered
              // on every live row it would be saved to each of them.
              fallbackRole={
                stillHeld(employment, employmentZone) &&
                employment.is_current_primary
                  ? (contact.title ?? undefined)
                  : undefined
              }
              canEdit={canEdit}
              readOnlyReason={readOnlyReason}
              actions={actions}
              onRemove={() => setRemoving(employment)}
              onEdit={() => {
                setEditing((prior) => ({
                  row: employment,
                  seq: (prior?.seq ?? 0) + 1,
                }));
                setEditingOpen(true);
              }}
            />
          ))}
        </SurfaceState>
        {noPrimaryEmployer && (
          <p className="t-caption">{t("contact.rail.noPrimaryEmployer")}</p>
        )}
        <ErrorLine error={more.error} />
        {more.hasNextPage && (
          <Button
            pending={more.isFetchingNextPage}
            onClick={() => more.fetchNextPage()}
          >
            {t("employment.more")}
          </Button>
        )}
        {!withheld && !importState && (
          <ImportedEmploymentHistory
            key={contact.id}
            view={importView}
            canEdit={canEdit}
            imported={imported}
          />
        )}
        {/* The guard falls only before the first row is ever edited: `editing`
            outlives the close, so from then on the dialog stays mounted and
            leaves with the employment it was opened on still drawn. */}
        {editing !== null && (
          <EmploymentEdit
            key={`${contact.id}:${editing.row.relationship_id}:${editing.seq}`}
            employment={editing.row}
            open={editingOpen}
            contactId={contact.id}
            onClose={() => setEditingOpen(false)}
            onSaved={() =>
              actions.invalidateWithCompany(editing.row.company_id)
            }
          />
        )}
        {adding.modal}
        {/* Remove is the irreversible verb — the connection and its history are
          gone, not merely dated — so it is the one that sits behind a
          confirm, unlike "mark as ended" which is an ordinary field edit. */}
        <ConfirmModal
          open={removing !== null}
          onClose={() => {
            setRemoving(null);
            actions.remove.reset();
          }}
          title={t("contact.rail.removeEmploymentTitle")}
          confirmLabel={t("rel.remove")}
          confirmVariant="danger"
          onConfirm={() => {
            if (removing) {
              actions.remove.mutate(removing, {
                onSuccess: () => setRemoving(null),
              });
            }
          }}
          pending={actions.remove.isPending}
          error={
            actions.remove.isError
              ? problemMessageOf(actions.remove.error, t)
              : null
          }
        >
          <p className="t-body">
            {t("contact.rail.removeEmploymentBody", {
              company: removing?.company_name ?? t("field.unset"),
            })}
          </p>
        </ConfirmModal>
      </PanelBody>
    </Panel>
  );
}

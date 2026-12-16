import {
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { DateRangeText } from "../../components/relationshiprows";
import { Button, Field, Modal, TextInput } from "../../design-system/atoms";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import {
  RecordPicker,
  type RecordPickerCandidate,
} from "../../design-system/recordpicker";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { refreshCompanyContacts } from "../../lib/companycontacts.keys";
import { today, useEmploymentZone } from "../../lib/employmentcurrency";
import { blankRequired, unwrap } from "../../lib/problem";
import { invalidateRecord } from "../../lib/recordwritekeys";
import { navigate } from "../../lib/router";
import { searchCompanyCandidates } from "./contactemployers";
import {
  type EmploymentStatusChoice,
  EmploymentStatusFields,
  employmentDateFaults,
} from "./employmentstatusfields";
import "../../design-system/querystates.css";

type Item = components["schemas"]["EmploymentImportItem"];
type Request = components["schemas"]["EmploymentImportRequest"];
type Report = components["schemas"]["EmploymentImportReport"];
type Contact360 = components["schemas"]["Contact360"];

// The bought episodes no linked employment answers yet. The panel's empty line
// reads this too, so it cannot call the panel empty while episodes still show.
export function useEmploymentImport(view: Contact360, enabled: boolean) {
  const id = view.contact.id;
  const hasEvidence =
    view.provider_profiles?.some(
      (profile) => profile.current_employment || profile.job_history.length > 0,
    ) ?? false;
  const reading = useQuery({
    queryKey: ["employmentImport", id],
    enabled: enabled && hasEvidence,
    queryFn: async () => {
      return unwrap(
        await api.GET("/contacts/{id}/employment-import", {
          params: { path: { id } },
        }),
      );
    },
  });
  const linkedIds = new Set(
    view.employments?.data.map((role) => role.relationship_id),
  );
  const outstanding = hasEvidence
    ? (reading.data?.items ?? []).filter(
        (item) =>
          item.state !== "dismissed" &&
          (!item.relationship_id || !linkedIds.has(item.relationship_id)),
      )
    : [];
  return { hasEvidence, reading, outstanding };
}

export type EmploymentImport = ReturnType<typeof useEmploymentImport>;

// A job filed under a company moves its counts; the report names each company.
async function refreshMatchedCompanies(
  client: QueryClient,
  report: Report,
): Promise<void> {
  const companies = new Set(
    report.items.flatMap((item) => (item.company_id ? [item.company_id] : [])),
  );
  if (companies.size === 0) return refreshCompanyContacts(client, undefined);
  await Promise.all(
    [...companies].map((id) => refreshCompanyContacts(client, id)),
  );
}

export function ImportedEmploymentHistory({
  view,
  canEdit,
  imported,
}: Readonly<{
  view: Contact360;
  canEdit: boolean;
  imported: EmploymentImport;
}>) {
  const t = useT();
  const client = useQueryClient();
  const id = view.contact.id;
  const { hasEvidence, reading, outstanding } = imported;
  const [resolving, setResolving] = useState<Item | null>(null);
  const apply = useMutation({
    mutationFn: async ({
      contactId,
      body,
    }: {
      contactId: string;
      body: Request;
    }) => {
      return unwrap(
        await api.POST("/contacts/{id}/employment-import", {
          params: { path: { id: contactId } },
          body,
        }),
      );
    },
    onSuccess: async (report) => {
      client.setQueryData(["employmentImport", report.contact_id], report);
      await invalidateRecord(client, "contact", report.contact_id);
      await refreshMatchedCompanies(client, report);
      await client.invalidateQueries({
        queryKey: ["contactEmployments", report.contact_id],
      });
      setResolving(null);
    },
  });
  if (!hasEvidence) return null;
  const groups = new Map<string, Item[]>();
  for (const item of outstanding) {
    const company = item.company_id ?? item.company_name.toLowerCase();
    groups.set(company, [...(groups.get(company) ?? []), item]);
  }
  return (
    <div className="form-stack">
      {/* A read's warnings are a fact of that read, not news. */}
      {reading.data?.warnings?.map((warning) => (
        <ErrorLine standing key={warning}>
          {warning}
        </ErrorLine>
      ))}
      {reading.isPending && <p>{t("employment.importLoading")}</p>}
      <ErrorLine error={reading.error} />
      {canEdit && outstanding.some((item) => item.state === "pending") && (
        <Button
          disabled={apply.isPending}
          onClick={() =>
            apply.mutate({
              contactId: id,
              body: { action: "apply", resolve_group: false },
            })
          }
        >
          {t("employment.apply")}
        </Button>
      )}
      {[...groups.entries()].map(([group, items]) => (
        <div key={group} className="form-stack">
          {items[0]?.company_id ? (
            <Button
              variant="ghost"
              onClick={() => {
                const company = items[0]?.company_id;
                if (company) navigate({ screen: "companies", id: company });
              }}
            >
              {items[0].company_name}
            </Button>
          ) : (
            <strong>{items[0]?.company_name}</strong>
          )}
          {items.map((item) => (
            <div key={item.key} className="form-stack">
              <span>{item.role || t("field.unset")}</span>
              <span className="t-caption">
                <DateRangeText
                  start={item.started ?? ""}
                  end={item.ended ?? ""}
                />{" "}
                · {t(`employment.status.${item.employment_status}`)} ·{" "}
                {item.provider}
              </span>
              {item.state !== "linked" && (
                <span>
                  {t(
                    item.state === "needs_review"
                      ? "employment.review"
                      : "employment.matchNeeded",
                  )}
                </span>
              )}
              {canEdit && item.state !== "linked" && (
                <div className="card-actions">
                  <Button
                    disabled={apply.isPending}
                    onClick={() => {
                      apply.reset();
                      setResolving(item);
                    }}
                  >
                    {t("employment.resolve")}
                  </Button>
                  <Button
                    disabled={apply.isPending}
                    onClick={() =>
                      apply.mutate({
                        contactId: id,
                        body: {
                          action: "dismiss",
                          key: item.key,
                          resolve_group: false,
                        },
                      })
                    }
                  >
                    {t("employment.dismiss")}
                  </Button>
                </div>
              )}
            </div>
          ))}
        </div>
      ))}
      {reading.data?.items
        .filter((item) => item.state === "linked" && item.research_state)
        .map(
          (item, index, items) =>
            items.findIndex((peer) => peer.company_id === item.company_id) ===
              index && (
              <p key={item.key}>
                <Button
                  variant="ghost"
                  onClick={() => {
                    if (item.company_id)
                      navigate({ screen: "companies", id: item.company_id });
                  }}
                >
                  {item.company_name}
                </Button>{" "}
                · {t("employment.research")}:{" "}
                {item.research_state === "awaiting_research_policy"
                  ? t("employment.researchDeferred")
                  : item.research_state === "needs_website"
                    ? t("employment.researchNeedsWebsite")
                    : researchLabel(item.research_state ?? "", t)}
              </p>
            ),
        )}
      {!resolving && <ErrorLine error={apply.error} />}
      {resolving && (
        <EmploymentMatchModal
          key={resolving.key}
          item={resolving}
          pending={apply.isPending}
          error={apply.error}
          onClose={() => setResolving(null)}
          onSave={(body) => apply.mutate({ contactId: id, body })}
        />
      )}
    </div>
  );
}

function EmploymentMatchModal({
  item,
  pending,
  error,
  onClose,
  onSave,
}: Readonly<{
  item: Item;
  pending: boolean;
  error: unknown;
  onClose: () => void;
  onSave: (body: Request) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const heading = useId();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const employmentZone = useEmploymentZone();
  const [company, setCompany] = useState<RecordPickerCandidate | null>(null);
  const [domain, setDomain] = useState(item.domain ?? "");
  const [started, setStarted] = useState(item.started ?? "");
  const [ended, setEnded] = useState(item.ended ?? "");
  const [status, setStatus] = useState<EmploymentStatusChoice>(
    item.employment_status === "unknown" ? "" : item.employment_status,
  );
  return (
    <Modal open onClose={onClose} labelledBy={heading} intent="form">
      <Heading size="large" id={heading} className="t-h2 modal-title">
        {t("employment.resolve")}
      </Heading>
      <div className="form-stack" ref={faultsRoot}>
        <p>
          {item.company_name} · {item.role}
        </p>
        <Field label={t("contact.rail.employer")}>
          {(control) => (
            <RecordPicker
              id={control.id}
              aria-describedby={control["aria-describedby"]}
              searchTargets={searchCompanyCandidates}
              selected={company}
              onPick={(next) => {
                setCompany(next);
                faults.edited("domain");
              }}
              disabled={pending}
            />
          )}
        </Field>
        {!company && (
          <Field
            label={t("employment.website")}
            hint={t("employment.websiteHint")}
            required
            error={faults.of("domain")}
          >
            {(control) => (
              <TextInput
                {...control}
                value={domain}
                onChange={(event) => {
                  setDomain(event.target.value);
                  faults.edited("domain");
                }}
                disabled={pending}
              />
            )}
          </Field>
        )}
        <Field
          label={t("employment.start")}
          hint={t("employment.dateHint")}
          error={faults.of("start")}
        >
          {(control) => (
            <TextInput
              {...control}
              value={started}
              onChange={(e) => {
                setStarted(e.target.value);
                faults.edited("start");
              }}
              disabled={pending}
            />
          )}
        </Field>
        <EmploymentStatusFields
          status={status}
          onStatusChange={setStatus}
          end={ended}
          onEndChange={(next) => {
            setEnded(next);
            faults.edited("end");
          }}
          endError={faults.of("end")}
          disabled={pending}
          statusPlaceholder={t("employment.keepImportedStatus")}
        />
        <ErrorLine error={error} />
      </div>
      <div className="actions">
        <DialogCancel onClose={onClose} disabled={pending}>
          {t("create.cancel")}
        </DialogCancel>
        <Button
          variant="primary"
          disabled={pending}
          onClick={() => {
            const found = new Map([
              ...(company
                ? []
                : blankRequired(locale, {
                    domain: [t("employment.website"), domain],
                  })),
              ...employmentDateFaults(locale, t, {
                start: started,
                end: ended,
                status,
                today: today(employmentZone),
              }),
            ]);
            if (faults.show(found)) return;
            onSave({
              action: "resolve",
              resolve_group: true,
              key: item.key,
              company_id: company?.id,
              domain: company ? undefined : domain.trim(),
              employment_status: status || undefined,
              started,
              ended,
            });
          }}
        >
          {t("employment.saveMatch")}
        </Button>
      </div>
    </Modal>
  );
}

function researchLabel(state: string, t: ReturnType<typeof useT>): string {
  switch (state) {
    case "queued":
      return t("employment.research.queued");
    case "running":
      return t("employment.research.running");
    case "done":
      return t("employment.research.done");
    case "partial":
      return t("employment.research.partial");
    case "failed":
      return t("employment.research.failed");
    case "cancelled":
      return t("employment.research.cancelled");
    case "deferred":
      return t("employment.researchDeferred");
    default:
      return t("employment.researchQueued");
  }
}

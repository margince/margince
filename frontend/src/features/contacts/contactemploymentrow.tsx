import type { ReactNode } from "react";
import {
  CompanyMark,
  employerFacts,
  hasEmployerFacts,
  useEmployerSummary,
} from "../../components/contactemployersummary";
import { Button } from "../../design-system/atoms";
import { CompanyCard } from "../../design-system/companycard";
import { ErrorLine } from "../../design-system/errorline";
import { InlineText } from "../../design-system/inlinetext";
import { RemoveLinkMenu } from "../../design-system/projectlinks";
import { formatDateAbbrev } from "../../format/format";
import { formatMonthAbbrev } from "../../format/format.dates";
import { type Locale, useLocale, useT } from "../../i18n";
import {
  careerDate,
  stillHeld,
  useEmploymentZone,
} from "../../lib/employmentcurrency";
import { navigate } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import type { Employment, EmploymentActions } from "./contactemployers";
import "../../components/railrow.css";
import "./contact360.css";

// One employment edge: its company, the role there, the dates and a verb menu.
// The only place a per-company title is corrected; `contact.title` is another.
export function EmploymentRow({
  employment,
  canEdit,
  readOnlyReason,
  actions,
  onRemove,
  onEdit,
  showCompany = true,
  fallbackRole,
  mark,
}: Readonly<{
  employment: Employment;
  showCompany?: boolean;
  // The row's provenance mark, drawn beside the company button, never inside it.
  mark?: ReactNode;
  fallbackRole?: string;
  canEdit: boolean;
  readOnlyReason: string | undefined;
  actions: EmploymentActions;
  onRemove: () => void;
  onEdit: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const employmentZone = useEmploymentZone();
  const detail = employmentDetail(employment, t, locale, zone, employmentZone);
  const summary = useEmployerSummary(employment.company_id);
  const company = summary.data;
  const hasFacts = showCompany && hasEmployerFacts(company);
  const ending =
    actions.end.isPending &&
    actions.end.variables?.relationship_id === employment.relationship_id;
  // A settled mutation is no longer pending. Match errors by relationship
  // so only the failed row keeps its message after the mutation settles.
  const endFailed =
    actions.end.isError &&
    actions.end.variables?.relationship_id === employment.relationship_id;
  return (
    <CompanyCard
      layout="track"
      // Only the first row naming a company carries its mark; the slot stays
      // so every row's name and role line up under one another.
      logo={
        showCompany && (
          <CompanyMark
            companyId={employment.company_id}
            name={employment.company_name ?? t("field.unset")}
            logoUrl={company?.logo_url}
          />
        )
      }
      title={showCompany && <EmployerName employment={employment} />}
      badges={
        <>
          {mark}
          <EmploymentStatus employment={employment} />
        </>
      }
      facts={hasFacts && company ? employerFacts(company, t, locale) : null}
      actions={
        canEdit && (
          <RemoveLinkMenu
            name={employment.company_name ?? null}
            onRemove={onRemove}
          >
            <Button action="edit" onClick={onEdit}>
              {t("employment.edit")}
            </Button>
            {stillHeld(employment, employmentZone) && (
              <Button
                action="setEndDate"
                disabled={ending}
                onClick={() => actions.end.mutate(employment)}
              >
                {t("contact.rail.markEnded")}
              </Button>
            )}
          </RemoveLinkMenu>
        )
      }
    >
      <span className="pe-employment-role">
        <InlineText
          label={t("rel.role")}
          value={employment.role ?? ""}
          // The contact's own title stands in for a role nobody has recorded
          // on this employment yet. It goes in `suggested`, so it reads as
          // InlineText draws an unset field (muted) and not as a stored fact.
          // The ordinary "Add title" invitation applies only when there is
          // nothing else to suggest.
          placeholder={t("field.addTitle")}
          suggested={fallbackRole}
          canEdit={canEdit}
          readOnlyReason={readOnlyReason}
          onSave={(next) =>
            actions.update.mutateAsync({
              employment,
              body: { role: next || null },
            })
          }
        />
      </span>
      {detail && <span className="pe-colleague-proof t-caption">{detail}</span>}
      {endFailed && <ErrorLine error={actions.end.error} />}
    </CompanyCard>
  );
}
function EmployerName({ employment }: Readonly<{ employment: Employment }>) {
  const t = useT();
  return employment.company_name ? (
    <button
      type="button"
      onClick={() =>
        navigate({ screen: "companies", id: employment.company_id })
      }
    >
      {employment.company_name}
    </button>
  ) : (
    <span className="inlinetext">{t("field.unset")}</span>
  );
}

function EmploymentStatus({
  employment,
}: Readonly<{ employment: Employment }>) {
  const t = useT();
  const employmentZone = useEmploymentZone();
  if (stillHeld(employment, employmentZone)) {
    return <span className="pe-rail-value-good">{t("rel.current")}</span>;
  }
  return (
    <span className="t-caption">
      {t(
        employment.employment_status === "unknown"
          ? "employment.status.unknown"
          : "employment.status.former",
      )}
    </span>
  );
}

function employmentDetail(
  employment: Employment,
  t: ReturnType<typeof useT>,
  locale: Locale,
  zone: string,
  employmentZone: string,
): string {
  // A line the reader scans, so the abbreviated month.
  const day = (value: string) => formatDateAbbrev(value, locale, zone);
  const month = (value: string) => formatMonthAbbrev(value, locale);
  const start = employment.started_at
    ? careerDate(
        employment.started_at,
        employment.started_precision,
        day,
        month,
      )
    : undefined;
  const end = employment.ended_at
    ? careerDate(employment.ended_at, employment.ended_precision, day, month)
    : undefined;
  if (start && end) {
    return `${start} – ${end}`;
  }
  if (end) {
    return t("rel.endedOn", { when: end });
  }
  if (start) {
    return `${start} – ${t(stillHeld(employment, employmentZone) ? "employment.status.current" : employment.employment_status === "unknown" ? "employment.status.unknown" : "employment.status.former")}`;
  }
  return "";
}

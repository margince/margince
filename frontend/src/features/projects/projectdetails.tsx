// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { CompanyPeekLink } from "../../components/companypeek";
import {
  useCustomFieldDisplay,
  useCustomFieldLabel,
  useObjectCustomFields,
} from "../../components/customfields.form";
import { OwnerName } from "../../components/entityref";
import { useSectionEdit } from "../../components/sectionedit";
import { Badge } from "../../design-system/atoms";
import { useLineClamped } from "../../design-system/lineclamp";
import { provenanceLabel } from "../../design-system/provenance";
import { provenanceOf } from "../../design-system/provenanceof";
import {
  type DetailRow,
  RecordDetails,
} from "../../design-system/recorddetails";
import { sectionState } from "../../design-system/surfacestate";
import { calendarDaysUntil } from "../../format/daysuntil";
import { formatNumber } from "../../format/format";
import {
  formatDateAbbrev,
  formatDayMonthNearYear,
} from "../../format/format.dates";
import { relativeTimeFormat } from "../../format/formatters";
import { type Locale, useLocale, useT } from "../../i18n";
import { useMemberName } from "../../lib/membernames";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { useProjectEdit } from "./projectedit";
import type { Project } from "./projects.form";
import { timeUsed } from "./projectstanding";

// What a project is, under its name: the head's lines name the account and how
// far the work has run, and the details column holds the dates and the owner.

type Project360 = components["schemas"]["Project360"];

// Withheld and absent are different answers about a project's account: a
// project drawn with no company reads as one that has none.
function CompanyRef({ view }: Readonly<{ view: Project360 }>) {
  const t = useT();
  const company = view.company;
  const state = sectionState(
    view,
    "company",
    Boolean(company),
    company ? 1 : 0,
  );
  if (state === "withheld") {
    return (
      <span data-testid="project-company-withheld">{t("state.withheld")}</span>
    );
  }
  if (!view.project.company_id) {
    return (
      <span data-testid="project-company-none">{t("project.noCustomer")}</span>
    );
  }
  return <CompanyPeekLink companyId={view.project.company_id} />;
}

/** The head's lines under the name: the account, then Day N of M. */
export function ProjectSubtitle({ view }: Readonly<{ view: Project360 }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const used = timeUsed(view, zone);
  return (
    <>
      <span>
        <CompanyRef view={view} />
      </span>
      {used.kind === "running" && (
        <span>
          {t("project.head.dayOf", {
            day: formatNumber(used.day, locale),
            total: formatNumber(used.total, locale),
          })}
        </span>
      )}
    </>
  );
}

/**
 * The grants on the project, read once for the head's Shared pill and the
 * Visible to row. They use the key and shape the share dialog reads, so a
 * grant made there shows here at once. Project has no visibility field of its
 * own, so who it is shared with is the answer. A refused read draws neither.
 */
function useProjectGrants(projectId: string) {
  return useQuery({
    queryKey: ["record-grants", "project", projectId],
    retry: false,
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/record-grants", {
          params: {
            query: {
              record_type: "project",
              record_id: projectId,
              limit: 100,
            },
          },
        }),
      );
      return data.data;
    },
    select: (grants) => grants.length,
  });
}

/** "Shared" in the head, only when somebody holds a grant on the project. */
export function ProjectSharedPill({
  projectId,
}: Readonly<{ projectId: string }>) {
  const t = useT();
  const grants = useProjectGrants(projectId).data;
  return grants ? <Badge>{t("project.shared")}</Badge> : null;
}

/** The details column: the key facts, the owner, and how it was recorded. */
export function ProjectDetails({ view }: Readonly<{ view: Project360 }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const project = view.project;
  const edits = useSectionEdits(project);
  const moreRows = useMoreRows(project);
  // Counted from the instant the page was read, as the head's day line is.
  const asOf = new Date(view.as_of);
  const day = (value: string | null | undefined) =>
    value ? dayReading(value, locale, zone, asOf) : null;
  const closed = project.phase === "closed";
  const facts: DetailRow[] = [
    {
      key: "started",
      term: t("project.started"),
      value: day(project.started_at),
      empty: !project.started_at,
    },
    {
      key: "target",
      term: t("project.targetEnd"),
      value: day(project.target_end_date),
      empty: !project.target_end_date,
    },
    ...(closed
      ? [
          {
            key: "ended",
            term: t("project.aside.ended"),
            value: day(project.ended_at),
            empty: !project.ended_at,
          },
          {
            key: "reason",
            term: t("project.aside.closedReason"),
            value: project.closed_reason,
            empty: !project.closed_reason,
          },
        ]
      : []),
    {
      key: "description",
      term: t("project.description"),
      value: project.description && (
        <ProjectDescription text={project.description} />
      ),
      block: true,
      empty: !project.description,
    },
  ];
  const people: DetailRow[] = [
    {
      key: "owner",
      term: t("project.owner"),
      value: project.owner_id && (
        <OwnerName
          ownerId={project.owner_id}
          unowned={t("list.unowned")}
          face
        />
      ),
      empty: !project.owner_id,
    },
  ];
  return (
    <>
      <RecordDetails
        sections={[
          {
            key: "facts",
            label: t("record.details.about"),
            edit: edits.facts,
            rows: facts,
          },
          {
            key: "people",
            tier: "people",
            label: t("record.details.people"),
            edit: edits.people,
            rows: people,
          },
          {
            key: "more",
            tier: "more",
            label: t("record.details.more"),
            rows: moreRows,
          },
        ]}
      />
      {edits.element}
    </>
  );
}

// "in 14 days · 16 Dec", "3 months ago · 4 Sep": how far off first, then the
// day. Past six weeks a count of days stops reading as a distance.
function dayReading(
  value: string,
  locale: Locale,
  zone: string,
  now: Date,
): string {
  const days = calendarDaysUntil(value, zone, now);
  const far = Math.abs(days);
  const when =
    far < 45
      ? relativeTimeFormat(locale, { numeric: "auto" }).format(days, "day")
      : relativeTimeFormat(locale, { numeric: "always" }).format(
          far < 365 ? Math.round(days / 30.44) : Math.round(days / 365.25),
          far < 365 ? "month" : "year",
        );
  return `${when} · ${formatDayMonthNearYear(value, locale, zone, now)}`;
}

// The clamp only shortens the text; the toggle shows only when it hides some.
function ProjectDescription({ text }: Readonly<{ text: string }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [setBox, clipped] = useLineClamped(open, text);
  const textId = useId();
  return (
    <>
      <span
        ref={setBox}
        id={textId}
        className="project-description"
        data-clamped={open ? undefined : ""}
      >
        {text}
      </span>
      {(clipped || open) && (
        <button
          type="button"
          className="link-button project-description-toggle"
          aria-expanded={open}
          aria-controls={textId}
          onClick={() => setOpen(!open)}
        >
          {t(open ? "standing.noteLess" : "standing.noteMore")}
        </button>
      )}
    </>
  );
}

// Each tier's Edit over the project's one edit; Edit project holds the custom
// fields.
function useSectionEdits(project: Project) {
  const t = useT();
  const edit = useProjectEdit(project);
  const facts = useSectionEdit(edit, {
    label: t("record.details.about"),
    // A project gets its end day once it is closed, as its row does.
    keys: [
      "started_at",
      "target_end_date",
      ...(project.phase === "closed" ? ["ended_at"] : []),
      "description",
    ],
  });
  const people = useSectionEdit(edit, {
    label: t("record.details.people"),
    keys: ["owner_id"],
  });
  return {
    facts: facts.edit,
    people: people.edit,
    element: (
      <>
        {facts.element}
        {people.element}
      </>
    ),
  };
}

// Reference data: who entered the project, when, and its custom fields that
// hold a value.
function useMoreRows(project: Project): DetailRow[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const cf = useObjectCustomFields("project");
  const display = useCustomFieldDisplay();
  const fieldLabel = useCustomFieldLabel();
  const record: Record<string, unknown> = project;
  return [
    {
      key: "entered_by",
      term: t("trust.enteredBy"),
      value: <ProjectSource project={project} />,
    },
    {
      key: "created",
      term: t("list.created"),
      value: formatDateAbbrev(project.created_at, locale, zone),
    },
    ...cf.fields.map((field) => {
      const value = display(field, record[field.column_name]);
      return {
        key: field.column_name,
        term: fieldLabel(field),
        value,
        empty: !value,
      };
    }),
  ];
}

function ProjectSource({ project }: Readonly<{ project: Project }>) {
  const t = useT();
  const viewerId = useViewerId();
  const provenance = provenanceOf(
    project.captured_by,
    viewerId,
    project.author,
    project.source,
  );
  const authorName = useMemberName(
    provenance.kind === "human" ? provenance.userId : undefined,
  );
  return provenanceLabel(provenance, t, () => authorName.data ?? undefined);
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Hash } from "lucide-react";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import { usePageName } from "../../app/pagemeta";
import { ArchivedBadge } from "../../components/archivedbadge";
import { CreateAction } from "../../components/create";
import { EntityRef } from "../../components/entityref";
import {
  type ListPage,
  type ListQuery,
  type ListReach,
  ListTable,
  listFetchLimit,
  useListQuery,
} from "../../components/listquery";
import { useOwnerChips } from "../../components/ownerdials";
import { useProjectCreateForm } from "../../components/projectcreateform";
import {
  PHASE_LABEL,
  PROJECT_PHASES,
  type Project,
  type ProjectPhase,
} from "../../components/projectform";
import {
  EmptyCreateLink,
  lastActivityColumn,
  ownerColumn,
} from "../../components/recordlist";
import { Badge } from "../../design-system/atoms";
import { ABSENT } from "../../format/absent";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { PROJECTS_INITIAL_SORT } from "../../lib/listopenings";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "../lists/savedviews";
import "./projects.css";

// The projects list: every body of work the reader may see, newest activity
// first, narrowed by phase. A project starts during the deal and outlives
// close-won, which is why this list is not a column of the pipeline board —
// a project in delivery has no stage to stand in.

async function fetchProjectsPage(
  query: ListQuery,
  cursor: string | null,
  signal?: AbortSignal,
  reach?: ListReach,
): Promise<ListPage<Project>> {
  const data = unwrap(
    await api.GET("/projects", {
      signal,
      params: {
        query: {
          q: query.q || undefined,
          sort: query.sort || undefined,
          include_archived: query.includeArchived || undefined,
          cursor: cursor || undefined,
          limit: listFetchLimit(query.perPage, reach),
          offset: reach?.offset,
          // Passed through whole, not narrowed to a typed subset. The endpoint
          // answers a field outside its allow-list with a 422 the table renders.
          // A refused saved view is better shown refused than as an unfiltered tab.
          ...query.filters,
        },
      },
    }),
  );
  return {
    data: data.data,
    page: {
      next_cursor: data.page.next_cursor ?? null,
      has_more: data.page.has_more,
      total: data.page.total,
    },
  };
}

// A null company_id is a hidden customer only when masked_fields says so;
// otherwise the project has none, as on the project page. The desktop cell
// sits outside the row's link, so it links to the company.
function ProjectCompanyCell({
  project,
  none,
  asText,
}: Readonly<{ project: Project; none: ReactNode; asText?: boolean }>) {
  const t = useT();
  if (project.company_id) {
    return <EntityRef kind="company" id={project.company_id} asText={asText} />;
  }
  return project.masked_fields?.includes("company_id") ? (
    <span data-testid="project-company-withheld">{t("state.withheld")}</span>
  ) : (
    none
  );
}

/**
 * The phase as a neutral pill. A phase is where the work stands, not a call to
 * act, so no phase takes a tone.
 */
export function PhaseBadge({ phase }: Readonly<{ phase: ProjectPhase }>) {
  const t = useT();
  return <Badge>{t(labelFor(PHASE_LABEL, phase))}</Badge>;
}

/**
 * The key as a tag. A key is the handle a human writes in a subject line. It
 * is a fact beside the name, not a status and not a control, so it takes no edge.
 */
export function ProjectKeyTag({
  projectKey,
}: Readonly<{ projectKey: string }>) {
  const t = useT();
  return (
    <Badge job="category" icon={Hash}>
      {/* What the key is FOR, on the tag rather than as a line of its own.
        A reader learns it once by hovering the code they are already looking
        at; a permanent sentence under the title pays every day for a lesson
        taught once, which is what it was doing. */}
      <span title={t("project.keyMinted", { key: projectKey })}>
        {projectKey}
      </span>
    </Badge>
  );
}

/** The list header's create verb; `#/projects/new` opens its form. */
function NewProjectAction({ open }: Readonly<{ open: boolean }>) {
  const t = useT();
  const form = useProjectCreateForm();
  return (
    <CreateAction
      label={t("project.new")}
      requires={{ object: "project", action: "create" }}
      invalidate="projects"
      screen="projects"
      listCreate={{ open }}
      create={form.create}
      onValuesChange={form.onValuesChange}
      resolveExisting={(_code, id) => ({ screen: "projects", id })}
      fields={form.fields}
    />
  );
}

const PHASE_CHIP_OPTIONS: { value: ProjectPhase; label: MessageKey }[] =
  PROJECT_PHASES.map((phase) => ({
    value: phase,
    label: labelFor(PHASE_LABEL, phase),
  }));

export function ProjectsScreen({
  startCreating = false,
}: Readonly<{ startCreating?: boolean }>) {
  const t = useT();
  const pageName = usePageName("projects");
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const savedViews = useSavedViewTabs("projects");
  const ownerChips = useOwnerChips();
  const state = useListQuery<Project>({
    key: "projects",
    initialSort: PROJECTS_INITIAL_SORT,
    fetchPage: fetchProjectsPage,
    readsAtOffset: { rowKey: (project) => project.id },
  });
  const createAction = <NewProjectAction open={startCreating} />;

  return (
    <div className="wrap">
      <ListTable
        customFieldsKind="project"
        title={pageName}
        state={state}
        unit="unit.projects"
        action={createAction}
        searchHint="project.searchHint"
        emptyAction={
          <EmptyCreateLink
            screen="projects"
            requires={{ object: "project", action: "create" }}
            label={t("project.new")}
          />
        }
        columns={[
          {
            key: "name",
            header: t("project.name"),
            cell: (project: Project) => (
              <span className="project-name-cell">
                <strong>{project.name}</strong>
                {project.key && <ProjectKeyTag projectKey={project.key} />}
                {project.archived_at && <ArchivedBadge />}
              </span>
            ),
            sort: "name",
            fixed: true,
          },
          {
            key: "company",
            header: t("project.company"),
            cell: (project: Project) => (
              <ProjectCompanyCell
                project={project}
                none={<span data-testid="project-company-none">{ABSENT}</span>}
              />
            ),
            // By the company's NAME. One outside this reader's scope orders
            // the page by nothing rather than by a name it withholds.
            sort: "company_id",
            phone: "caption",
            // A project with no company leaves the phone caption, not a dash.
            folded: (project: Project) => (
              <ProjectCompanyCell project={project} none={null} asText />
            ),
          },
          {
            key: "phase",
            header: t("project.phaseLabel"),
            // By how LIVE the work is — delivering, pursuing, initiative, then
            // closed — which is the arrangement the account page already uses.
            // Alphabetical would be that order shuffled.
            sort: "phase",
            phone: "end",
            cell: (project: Project) => <PhaseBadge phase={project.phase} />,
          },
          ownerColumn<Project>(t),
          lastActivityColumn<Project>(t, locale, readerZone),
        ]}
        saveView={<SaveViewAction resource="projects" state={state} />}
        notice={<SavedViewsFailure resource="projects" />}
        rowKey={(project) => project.id}
        rowRoute={(project) => ({ screen: "projects", id: project.id })}
        dataViews={savedViews}
        dataChips={ownerChips}
        chips={[
          {
            key: "phase",
            label: "project.phaseLabel",
            allLabel: "project.filterPhaseAll",
            options: PHASE_CHIP_OPTIONS,
          },
        ]}
        views={[
          { label: "list.viewAll", sort: "-last_activity_at" },
          {
            label: "project.viewDelivering",
            sort: "-last_activity_at",
            filters: { phase: "delivering" },
          },
        ]}
      />
    </div>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import type { CreateField } from "../../components/create";
import { useEntityName } from "../../components/entityref";
import type { Project } from "../../components/projectform";
import {
  type ProjectOwnerPicker,
  projectOwnerField,
} from "../../components/projectownerfield";
import { AppLink } from "../../design-system/applink";
import { FieldGuard } from "../../design-system/rbac";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { ENTITY } from "../../lib/entity";
import { useHealthScope } from "../../lib/healthscope";
import { unwrap } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import "./deal360/deal360.css";

// Where a deal meets its project: the picker on the deal form (with the
// inline "new project" it can grow), the chip on the deal page, and the one
// prompt a won deal without a project gets.

type Deal = components["schemas"]["Deal"];

/**
 * The option value that means "make a new project for this deal". Not a
 * uuid, so it can never collide with a real project id, and not empty, which
 * is the "no project" answer.
 */
export const NEW_PROJECT = "__new_project__";

/** The deal form's key for the owner of the project it starts. */
export const NEW_PROJECT_OWNER = "new_project_owner_id";

/**
 * The live projects of ONE company, asked of the server, and NOTHING when there
 * is no company to ask about.
 *
 * The difference from `useOpenProjects` is which question is being asked. "What
 * projects exist" has an answer without a company, and the create form pages
 * them and narrows on the anchor itself. "What may THIS deal take" does not: a
 * deal with no company shares a company with no project, so answering with the
 * whole installation offers pairings the server refuses
 * (deal_project_same_company, 422). A caller acting on one deal uses this.
 */
export function useProjectsOfCompany(companyId?: string): Project[] {
  return useProjectPage(companyId, Boolean(companyId)).projects;
}

type ReadState = "loading" | "failed" | "partial" | "ready";

/**
 * The same read, with the state of the answer. An empty list can mean the read
 * is in flight, failed, or was cut short by the server. None of those is "the
 * company has no project", so a caller offering a first project checks "ready".
 */
export function useProjectsOfCompanyRead(companyId?: string): {
  projects: Project[];
  state: ReadState;
} {
  return useProjectPage(companyId, Boolean(companyId));
}

function useProjectPage(
  companyId: string | undefined,
  enabled: boolean,
): { projects: Project[]; state: ReadState } {
  const readerScope = useHealthScope();
  const projects = useQuery({
    queryKey: ["projects", "open", companyId ?? "all", readerScope ?? ""],
    queryFn: async () => {
      const page = unwrap(
        await api.GET("/projects", {
          params: {
            query: {
              ...(companyId ? { company_id: companyId } : {}),
              limit: 200,
            },
          },
        }),
      );
      // A page the server cut short may hide a live project behind closed
      // ones, so it is never read as "the company has none".
      return { rows: page.data, complete: !page.page.has_more };
    },
    enabled: enabled && readerScope !== undefined,
    staleTime: 60_000,
  });
  let state: ReadState = "loading";
  if (projects.isError) {
    state = "failed";
  } else if (projects.data) {
    state = projects.data.complete ? "ready" : "partial";
  }
  return {
    projects: (projects.data?.rows ?? []).filter(
      (project) => project.phase !== "closed",
    ),
    state,
  };
}

/**
 * The project fields of the deal form: the picker, and the two fields that
 * appear when the reader chooses to start a project here. The picker offers
 * only the projects of the company the SAME form has chosen — the server
 * refuses a project on another company (422) — and stays disabled until a
 * company is named; a project picked under one company is cleared when the
 * company changes.
 */
export function dealProjectFields(
  t: (key: MessageKey) => string,
  projects: readonly Project[],
  // The project this deal already names, kept on the list even when the
  // open-projects page does not reach it (a closed one, say), so the edit
  // form shows the value it has rather than a blank picker whose save would
  // clear it.
  current?: { id: string; label: string },
  // The company `projects` was read FOR. Both forms now read per company — the
  // create form follows the answers the open form publishes — so the list is
  // always the server's answer about one company, and this says which.
  //
  // It is still compared against the form's own answer, and the gap it covers
  // is a render rather than a workaround: the reader changes the company, the
  // new query is in flight, and for that moment the list on hand is the
  // previous company's. Offering it would let a save carry a pairing the server
  // refuses (deal_project_same_company, 422), so the picker holds nothing until the
  // answer for the company on screen arrives.
  narrowedFor?: string,
  // Who the new project's owner may be; absent, the server makes the reader
  // its owner.
  owner?: ProjectOwnerPicker,
): CreateField[] {
  const startsProject = (values: Record<string, string>) =>
    values.project_id === NEW_PROJECT;
  return [
    {
      key: "project_id",
      label: "deal.project",
      type: "select",
      optionsFor: (values) => {
        const company = values.company_id ?? "";
        if (!company) {
          return [];
        }
        // A list the server narrowed is trustworthy only for the company it
        // was narrowed FOR. While a read for a newly chosen company is in
        // flight, this page still answers about the previous one, and the
        // honest answer is none: a list row names only a project's anchor
        // company, so nothing here can tell which of the new company's
        // projects belong.
        const stale = narrowedFor !== company;
        const reachable = stale ? [] : projects;
        // The NAME alone. The key belongs where a reader needs to recognise it
        // — a subject line, the project's own chip — and a picker of one
        // company's projects is already unambiguous without it.
        const options = reachable.map((project) => ({
          value: project.id,
          label: project.name,
        }));
        return [
          // The project the deal already names, kept on the list so the edit
          // form shows the value it has. NOT when the form has moved to
          // another company: that project belongs to the one it left, and
          // keeping it offered is what lets a save carry the old pairing into
          // the new company. Dropping it here is what withdraws it —
          // `submittedValues` blanks a dependent value the options no longer
          // offer.
          ...(current &&
          !stale &&
          !options.some((option) => option.value === current.id)
            ? [{ value: current.id, label: current.label }]
            : []),
          ...options,
          { value: NEW_PROJECT, label: t("deal.projectNew") },
        ];
      },
    },
    {
      key: "new_project_name",
      label: "project.name",
      required: true,
      showWhen: startsProject,
    },
    ...(owner
      ? projectOwnerField(t, owner, {
          key: NEW_PROJECT_OWNER,
          label: "deal.newProjectOwner",
          mode: "create",
        }).map((field) => ({ ...field, showWhen: startsProject }))
      : []),
  ];
}

/**
 * The project id the deal body should carry, creating the project first when
 * the form asked for a new one. The new project is born on the deal's
 * company — the one company the two are required to share.
 */
export async function resolveDealProject(
  values: Record<string, string>,
  companyId: string | null,
  t: (key: MessageKey) => string,
  idempotencyKey?: string,
): Promise<string | null> {
  const picked = values.project_id?.trim() ?? "";
  if (picked !== NEW_PROJECT) {
    return picked || null;
  }
  if (!companyId) {
    throw new Error(t("deal.projectNeedsCompany"));
  }
  const data = unwrap(
    await api.POST("/projects", {
      params: { header: { "Idempotency-Key": idempotencyKey } },
      body: {
        name: values.new_project_name?.trim() ?? "",
        company_id: companyId,
        owner_id: values[NEW_PROJECT_OWNER]?.trim() || null,
        source: "manual",
      },
    }),
  );
  return data.id;
}

/** The deal's project as one line under its name, or nothing when it has none. */
// A deal names its one project here rather than in the ProjectLinks section
// every other record draws. The deal's form already sets that pointer, and a
// section offering "attach" beside it would be two controls writing one column.
export function DealProjectLine({ deal }: Readonly<{ deal: Deal }>) {
  const t = useT();
  const { name } = useEntityName("project", deal.project_id);
  // A withheld project keeps its line and carries the mask: drawing nothing
  // would read as a deal with no project.
  if (deal.masked_fields?.includes("project_id")) {
    return (
      <div className="deal-project-line">
        {t("deal.project")} <FieldGuard mode="masked" />
      </div>
    );
  }
  if (!deal.project_id) {
    return null;
  }
  return (
    <div className="deal-project-line">
      {t("deal.project")}{" "}
      <AppLink
        href={routeHash(ENTITY.project.route(deal.project_id))}
        data-testid="deal-project"
      >
        {name ?? t("deal.projectUnnamed")}
      </AppLink>
    </div>
  );
}

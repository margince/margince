// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Briefcase } from "lucide-react";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { CreateAction } from "../../components/create";
import { useProjectCreateForm } from "../../components/projectcreateform";
import type { Project } from "../../components/projectform";
import { Button, Field } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { dealRecordKeys } from "../../lib/activitykeys";
import { useCanWrite, useCanWriteRecord } from "../../lib/capability";
import { fromHere } from "../../lib/navigatefrom";
import { problemMessageOf, throwProblem } from "../../lib/problem";
import { DealDeliveryHandoff } from "./dealdeliveryhandoff";
import { useProjectsOfCompanyRead } from "./dealproject";
import "./deal360/deal360.css";

// The one offer a won deal without a project gets, whatever its company holds:
// none, one or several live projects. Only a click creates or attaches.

type Deal = components["schemas"]["Deal"];

const NEW_PROJECT_CHOICE = "__new__";

type Handoff = {
  dealId: string;
  version: number | undefined;
  project: Project;
  attached: boolean;
};

function useAttachAndAdvance(deal: Deal, close: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: Handoff) => {
      if (!input.attached) {
        const patched = await api.PATCH("/deals/{id}", {
          params: {
            path: { id: input.dealId },
            ...ifMatch(requireVersion(input.version)),
          },
          body: { project_id: input.project.id },
        });
        if (patched.error) {
          throwProblem(patched.error);
        }
      }
      // A project already in delivery is not moved again: the server may
      // refuse that advance, and the deal is attached either way.
      if (input.project.phase !== "delivering") {
        const advanced = await api.POST("/projects/{id}/advance", {
          params: {
            path: { id: input.project.id },
            ...ifMatch(requireVersion(input.project.version)),
          },
          body: { to_phase: "delivering", reason: null },
        });
        if (advanced.error) {
          throwProblem(advanced.error);
        }
      }
      return input.project;
    },
    onMutate: fromHere,
    onSuccess: (project, _input, from) => {
      close();
      for (const queryKey of dealRecordKeys(deal.id)) {
        queryClient.invalidateQueries({ queryKey });
      }
      queryClient.invalidateQueries({ queryKey: ["deals"] });
      queryClient.invalidateQueries({ queryKey: ["project", project.id] });
      queryClient.invalidateQueries({ queryKey: ["projects"] });
      from.navigate({ screen: "projects", id: project.id });
    },
    // Whatever landed before the failure is real: re-read both records so
    // the offer says what is still owed rather than what was owed.
    onError: (_error, input) => {
      close();
      for (const queryKey of dealRecordKeys(input.dealId)) {
        queryClient.invalidateQueries({ queryKey });
      }
      queryClient.invalidateQueries({
        queryKey: ["project", input.project.id],
      });
      queryClient.invalidateQueries({ queryKey: ["projects"] });
    },
  });
}

// The create form opened for this deal; saving makes the project with the deal
// attached in one request and opens it.
function StartWithNewProject({ deal }: Readonly<{ deal: Deal }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const form = useProjectCreateForm({
    pinned: deal.company_id ?? undefined,
    deal: { id: deal.id, name: deal.name, ownerId: deal.owner_id ?? null },
  });
  return (
    <CreateAction
      label={t("deal.startDelivery")}
      title={t("deal.startDeliveryNewTitle")}
      testId="deal-start-delivery"
      requires={{ object: "project", action: "create" }}
      invalidate="projects"
      screen="projects"
      create={form.create}
      onValuesChange={form.onValuesChange}
      fields={form.fields}
      aboutId={deal.id}
      onCreated={() => {
        for (const queryKey of dealRecordKeys(deal.id)) {
          queryClient.invalidateQueries({ queryKey });
        }
        queryClient.invalidateQueries({ queryKey: ["deals"] });
      }}
    />
  );
}

function ProjectChoice({
  projects,
  canCreate,
  chosen,
  onChoose,
}: Readonly<{
  projects: readonly Project[];
  canCreate: boolean;
  chosen: string;
  onChoose: (value: string) => void;
}>) {
  const t = useT();
  const options = [
    ...projects.map((one) => ({ value: one.id, label: one.name })),
    ...(canCreate
      ? [{ value: NEW_PROJECT_CHOICE, label: t("deal.startDeliveryNew") }]
      : []),
  ];
  return (
    <Field label={t("deal.startDeliveryPick")}>
      {(control) => (
        <Select
          {...control}
          name="deal-start-delivery-project"
          options={options}
          value={chosen}
          onChange={onChoose}
          placeholder={t("deal.startDeliveryPickPlaceholder")}
        />
      )}
    </Field>
  );
}

function OfferBox({
  body,
  actions,
}: Readonly<{ body: ReactNode; actions?: ReactNode }>) {
  const t = useT();
  return (
    // The project is a nameable thing, so it keeps its own glyph over the
    // tone's.
    <Callout
      tone="info"
      kind="standing"
      icon={Briefcase}
      title={t("deal.startDeliveryTitle")}
      actions={actions}
    >
      {body}
    </Callout>
  );
}

function isOfferable(deal: Deal): boolean {
  // A withheld project arrives as null with `masked_fields` naming it, and
  // is not the same as none; an archived deal takes no writes at all.
  const masked = (deal.masked_fields ?? []).includes("project_id");
  return (
    deal.status === "won" && !masked && !deal.archived_at && !!deal.company_id
  );
}

/**
 * StartDeliveryPrompt is the next step of a won deal that names no project,
 * for a reader who may edit the deal. Which step depends on the live projects
 * of its company, read for this reader.
 */
export function StartDeliveryPrompt({ deal }: Readonly<{ deal: Deal }>) {
  const read = useProjectsOfCompanyRead(deal.company_id ?? undefined);
  const canEdit = useCanWriteRecord("deal", deal);
  if (!canEdit || !isOfferable(deal) || read.state !== "ready") {
    return null;
  }
  const named = read.projects.find((one) => one.id === deal.project_id);
  // The retry case: the deal already names a project but the advance failed,
  // so the project is still short of delivery.
  if (deal.project_id && (!named || named.phase === "delivering")) {
    return null;
  }
  // Attaching and advancing need write on the project. A readable project the
  // reader may not write still counts as delivery in place, so no second one
  // is offered over it.
  const attachable = read.projects.filter((one) => one.writable);
  if (
    named ? !named.writable : read.projects.length > 0 && !attachable.length
  ) {
    return null;
  }
  return (
    <DeliveryOffer
      deal={deal}
      projects={attachable}
      named={named}
      noneAtAll={read.projects.length === 0}
      onlyOne={read.projects.length === 1}
    />
  );
}

function DeliveryOffer({
  deal,
  projects,
  named,
  noneAtAll,
  onlyOne,
}: Readonly<{
  deal: Deal;
  projects: readonly Project[];
  named?: Project;
  noneAtAll: boolean;
  onlyOne: boolean;
}>) {
  const t = useT();
  const [review, setReview] = useState<Handoff | null>(null);
  const [chosen, setChosen] = useState("");
  const canCreate = useCanWrite("project", "create");
  const attach = useAttachAndAdvance(deal, () => setReview(null));
  const project =
    named ??
    (onlyOne ? projects[0] : undefined) ??
    projects.find((one) => one.id === chosen);
  let body: ReactNode;
  let actions: ReactNode;
  if (project) {
    const attached = deal.project_id === project.id;
    body = t(
      attached ? "deal.startDeliveryAttached" : "deal.startDeliveryBody",
      { project: project.name },
    );
    actions = (
      <Button
        variant="primary"
        disabled={attach.isPending}
        data-testid="deal-start-delivery"
        onClick={() =>
          setReview({
            dealId: deal.id,
            version: deal.version,
            project,
            attached,
          })
        }
      >
        {t("deal.startDelivery")}
      </Button>
    );
  } else if (noneAtAll) {
    body = t(
      canCreate ? "deal.startDeliveryNoProject" : "deal.startDeliveryNoRight",
    );
    actions = canCreate ? <StartWithNewProject deal={deal} /> : null;
  } else {
    body = t("deal.startDeliveryChoose");
    actions = (
      <>
        <ProjectChoice
          projects={projects}
          canCreate={canCreate}
          chosen={chosen}
          onChoose={setChosen}
        />
        {chosen === NEW_PROJECT_CHOICE && <StartWithNewProject deal={deal} />}
      </>
    );
  }
  return (
    <>
      <OfferBox body={body} actions={actions} />
      {review?.dealId === deal.id && (
        <DealDeliveryHandoff
          dealId={review.dealId}
          projectId={review.project.id}
          busy={attach.isPending}
          error={attach.error ? problemMessageOf(attach.error, t) : null}
          onClose={() => setReview(null)}
          onConfirm={() => attach.mutate(review)}
        />
      )}
      {/* An offer and the reason the last press failed are two claims; the
          second one is the surface's own danger tone. */}
      {attach.isError && (
        <Callout
          tone="danger"
          kind="outcome"
          title={t("deal.startDeliveryFailed")}
        >
          {problemMessageOf(attach.error, t)}
        </Callout>
      )}
    </>
  );
}

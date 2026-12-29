// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { useLocale, useT } from "../i18n";
import { useCanWrite } from "../lib/capability";
import { mapDealCreate } from "../lib/dealcreate";
import { translatedPipeline } from "../lib/labeltranslation";
import { useLeadingCurrencies } from "../lib/leadingcurrencies";
import { defaultPipelineOf, pipelinesOptions } from "../lib/pipelines.queries";
import { unwrap } from "../lib/problem";
import { TEXT_LIMITS } from "../lib/textlimits_gen";
import { CreateAction, type CreateField } from "./create";
import { useDealCreateFields } from "./dealcreatefields";
import { useOwnerPicker } from "./recordowners";

/**
 * Opens a deal on the company the reader stands on, so the form does not ask
 * for it. From a project page the deal also names the project.
 */
export function NewDealAction({
  companyId,
  companyName,
  projectId,
  onCreated,
  link,
}: Readonly<{
  companyId: string;
  companyName: string;
  // Drawn as a card's header link rather than a button.
  link?: boolean;
  projectId?: string;
  onCreated?: (deal: components["schemas"]["Deal"]) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const canCreate = useCanWrite("deal", "create");
  const target = useQuery({ ...pipelinesOptions, select: defaultPipelineOf });
  const leading = useLeadingCurrencies();
  const owner = useOwnerPicker(null);
  const pipeline = target.data && translatedPipeline(target.data, locale);
  const open =
    pipeline?.stages?.filter((stage) => stage.semantic === "open") ?? [];
  const dealFields = useDealCreateFields(owner, open);
  // With no open stage a deal has nowhere to land, so there is no button.
  if (!canCreate || !pipeline || open.length === 0) {
    return null;
  }

  const fields: CreateField[] = [
    {
      key: "name",
      label: "create.dealName",
      required: true,
      maxLength: TEXT_LIMITS.label,
    },
    ...dealFields.head,
    ...dealFields.details,
  ];

  const createDeal = async (
    values: Record<string, string>,
    _rows: unknown,
    idempotencyKey: string,
  ) => {
    return unwrap(
      await api.POST("/deals", {
        params: { header: { "Idempotency-Key": idempotencyKey } },
        body: mapDealCreate(
          { ...values, company_id: companyId, project_id: projectId ?? "" },
          pipeline.id,
          leading[0],
          locale,
        ),
      }),
      t,
    );
  };

  return (
    <CreateAction
      label={t("co.deal.new", { name: companyName })}
      requires={{ object: "deal", action: "create" }}
      // The page that offered the verb has to show the deal.
      invalidate={projectId ? "project" : "company360"}
      screen="deals"
      create={createDeal}
      fields={fields}
      aboutId={companyId}
      stay={onCreated !== undefined}
      onCreated={onCreated}
      link={link}
    />
  );
}

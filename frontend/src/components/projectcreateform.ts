// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import { useSettledValue } from "../design-system/debouncedsearch";
import { useT } from "../i18n";
import { useHealthScope } from "../lib/healthscope";
import { unwrap } from "../lib/problem";
import type { CreateField } from "./create";
import { useObjectCustomFields } from "./customfields.form";
import {
  mapProjectCreate,
  type Project,
  projectCreateFields,
  projectFields,
} from "./projectform";
import { useOwnerPicker } from "./recordowners";

// The one create-project form both call sites open. It holds the core fields,
// the suggested key, the starting phase, the deal and the custom fields.
// A company pinned by the company page drops the picker and rides the body.
// A deal handed in by the caller is the one deal on offer, whatever its status.
// The form opens named for it, owned by its owner and set to delivering.
export type StartingDeal = Readonly<{
  id: string;
  name: string;
  ownerId: string | null;
}>;

export function useProjectCreateForm({
  pinned,
  deal,
}: Readonly<{ pinned?: string; deal?: StartingDeal }> = {}): {
  fields: CreateField[];
  create: (values: Record<string, string>) => Promise<Project>;
  onValuesChange: (values: Record<string, string>) => void;
} {
  const t = useT();
  const cf = useObjectCustomFields("project", "create");
  const owner = useOwnerPicker(deal?.ownerId ?? null);
  const [values, setValues] = useState<Record<string, string>>({});
  const suggestedKey = useKeyPreview(values.name ?? "");
  const company = pinned ?? values.company_id ?? "";
  const found = useDealsOfCompany(deal ? "" : company);
  const deals = deal ? [{ value: deal.id, label: deal.name }] : found;
  const core = projectFields(t, {
    owner,
    mode: "create",
  }).filter((field) => pinned === undefined || field.key !== "company_id");
  const extras = projectCreateFields(t, { suggestedKey, deals });
  const fields = deal
    ? startingFrom(deal, owner.me, [...core, ...extras])
    : [...core, ...extras];
  const create = async (submitted: Record<string, string>) => {
    const answers =
      pinned === undefined ? submitted : { ...submitted, company_id: pinned };
    return unwrap(
      await api.POST("/projects", {
        body: { ...mapProjectCreate(answers), ...cf.toBody(submitted) },
      }),
      t,
    );
  };
  return {
    fields: [...fields, ...cf.formFields],
    create,
    onValuesChange: setValues,
  };
}

// The form as it opens for a deal: its name, its owner (blank means the
// reader), delivery as the phase, and the deal itself.
function startingFrom(
  deal: StartingDeal,
  me: string,
  fields: CreateField[],
): CreateField[] {
  const initial: Record<string, string> = {
    name: deal.name,
    owner_id: deal.ownerId && deal.ownerId !== me ? deal.ownerId : "",
    phase: "delivering",
    deal_id: deal.id,
  };
  return fields.map((field) =>
    field.key in initial ? { ...field, initial: initial[field.key] } : field,
  );
}

// The key a create of this name would mint, asked of the server once the name
// stops changing. Undefined while there is no name or no answer yet.
function useKeyPreview(name: string): string | undefined {
  const settled = useSettledValue(name.trim());
  const preview = useQuery({
    queryKey: ["projects", "key-preview", settled],
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/key-preview", {
          params: { query: { name: settled } },
        }),
      ).key,
    enabled: settled !== "",
    staleTime: 10_000,
  });
  return settled === "" ? undefined : preview.data;
}

// The open deals of the company the form names that have no project yet: the
// only deals the server links. It offers none until a company is chosen.
function useDealsOfCompany(
  companyId: string,
): readonly { value: string; label: string }[] {
  const readerScope = useHealthScope();
  const deals = useQuery({
    queryKey: ["deals", "of-company", companyId, readerScope ?? ""],
    queryFn: async () =>
      unwrap(
        await api.GET("/deals", {
          params: {
            query: { company_id: companyId, status: "open", limit: 100 },
          },
        }),
      ).data,
    enabled: companyId !== "" && readerScope !== undefined,
    staleTime: 60_000,
  });
  return (deals.data ?? [])
    .filter((deal) => !deal.project_id)
    .map((deal) => ({ value: deal.id, label: deal.name }));
}

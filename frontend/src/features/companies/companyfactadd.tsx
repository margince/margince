// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useUnsavedGuard } from "../../components/unsaved";
import { Field, TextInput } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useFieldFaults } from "../../design-system/savepage";
import { Select, type SelectOption } from "../../design-system/select";
import { useLocale, useT } from "../../i18n";
import { factFieldLabelKey } from "../../lib/factview";
import { valueFor } from "../../lib/labelfor";
import { blankRequired, problemMessageOf, unwrap } from "../../lib/problem";
import { settleFacts } from "./companyfacts.query";

type CompanyFact = components["schemas"]["CompanyFact"];
type FactCategory = CompanyFact["category"];
type FactField = CompanyFact["field"];

// The technical fields are absent on purpose: they are read from DNS and
// certificates, and the next website read would contradict a typed one.
const STATEABLE: Readonly<Record<FactCategory, readonly FactField[]>> = {
  offering: ["product", "service", "capability"],
  market: ["served_industry", "company_size", "geography", "language"],
  signal: ["named_customer", "certification", "partner", "quantified_outcome"],
  company: [
    "founded_year",
    "employee_range",
    "location",
    "phone",
    "contact_email",
  ],
};

type StatedFact = Readonly<{
  company: Readonly<{ id: string; is_anchor: boolean }>;
  category: FactCategory;
  field: FactField;
  value: string;
}>;

/** Stores a fact a colleague states, and answers with the stored fact. */
export function useAddFact() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ company, category, field, value }: StatedFact) =>
      unwrap(
        await api.POST("/companies/{id}/facts", {
          params: { path: { id: company.id } },
          body: { category, field, value: value.trim() },
        }),
      ),
    onSuccess: (_, sent) => settleFacts(queryClient, sent.company),
  });
}

/** A `category:field` pair a colleague may state, or undefined for any other. */
export function stateable(
  choice: string,
): Readonly<{ category: FactCategory; field: FactField }> | undefined {
  return CHOICES.find((one) => choiceOf(one) === choice);
}

const CATEGORIES: readonly FactCategory[] = [
  "offering",
  "market",
  "signal",
  "company",
];
const CHOICES = CATEGORIES.flatMap((category) =>
  valueFor(STATEABLE, category, []).map((field) => ({ category, field })),
);

function choiceOf(one: (typeof CHOICES)[number]): string {
  return `${one.category}:${one.field}`;
}

/** The form behind "Add fact": what kind it is, and its value. */
export function AddFactDialog({
  open,
  company,
  onClose,
  onAdded,
  returnFocusTo,
}: Readonly<{
  open: boolean;
  company: StatedFact["company"];
  onClose: () => void;
  onAdded: (fact: CompanyFact) => void;
  returnFocusTo: () => HTMLElement | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [kind, setKind] = useState("");
  const [value, setValue] = useState("");
  const add = useAddFact();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const options: SelectOption[] = CHOICES.map((one) => ({
    value: choiceOf(one),
    label: t(factFieldLabelKey(one.field)),
  }));
  const dirty = kind !== "" || value !== "";
  useUnsavedGuard(dirty);
  const close = () => {
    setKind("");
    setValue("");
    faults.show(new Map());
    add.reset();
    onClose();
  };
  const save = async () => {
    const missing = blankRequired(locale, {
      kind: [t("co.facts.addField"), kind],
      value: [t("co.facts.addValue"), value],
    });
    const chosen = stateable(kind);
    if (faults.show(missing) || !chosen) return;
    add.mutate(
      { company, ...chosen, value },
      {
        onSuccess: (fact) => {
          onAdded(fact);
          close();
        },
      },
    );
  };
  return (
    <ConfirmModal
      intent="form"
      open={open}
      onClose={close}
      title={t("co.facts.add")}
      confirmLabel={t("co.facts.addSave")}
      pending={add.isPending}
      error={add.error ? problemMessageOf(add.error, t) : undefined}
      unsaved={dirty}
      returnFocusTo={returnFocusTo}
      bodyRef={faultsRoot}
      onConfirm={save}
    >
      <Field label={t("co.facts.addField")} required error={faults.of("kind")}>
        {(control) => (
          <Select
            {...control}
            options={options}
            value={kind}
            onChange={(next) => {
              faults.edited("kind");
              setKind(next);
            }}
          />
        )}
      </Field>
      <Field label={t("co.facts.addValue")} required error={faults.of("value")}>
        {(control) => (
          <TextInput
            {...control}
            value={value}
            onChange={(event) => {
              faults.edited("value");
              setValue(event.target.value);
            }}
          />
        )}
      </Field>
    </ConfirmModal>
  );
}

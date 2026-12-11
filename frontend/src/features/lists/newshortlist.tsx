// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button, Field, Textarea, TextInput } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useFieldFaults } from "../../design-system/savepage";
import { Select } from "../../design-system/select";
import { useLocale, useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { type ListRecordType, useCreateList } from "../../lib/lists.queries";
import { fromHere } from "../../lib/navigatefrom";
import { blankRequired, refusalSentences } from "../../lib/problem";
import { RECORD_TYPE_LABEL } from "./listlibrary";
import {
  type ListAudience,
  ListAudienceFields,
  useDefaultAudience,
} from "./listsharing";

/** The record types a Shortlist is made for on this screen. */
const LIST_RECORD_TYPES = [
  "contact",
  "company",
  "deal",
  "lead",
] as const satisfies readonly ListRecordType[];

/**
 * "New Shortlist": an empty list of chosen records, named and typed here and
 * filled from a selection or a record page. A Live List is made from the
 * builder instead, where its filter is previewed before it is saved.
 */
export function NewShortlistAction() {
  const t = useT();
  const { locale } = useLocale();
  const defaultAudience = useDefaultAudience();
  const create = useCreateList();
  const [open, setOpen] = useState(false);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const nameLabel = t("lists.name");
  const purposeLabel = t("lists.purpose");
  const labels = { name: nameLabel, purpose: purposeLabel };
  const [name, setName] = useState("");
  const [purpose, setPurpose] = useState("");
  const [entityType, setEntityType] = useState<ListRecordType>("contact");
  const [audience, setAudience] = useState<ListAudience>(defaultAudience);
  return (
    <>
      <Button
        onClick={() => {
          // Every opening starts from nothing typed before: a kept draft under
          // a reset audience would be shared wider than the reader chose.
          setName("");
          setPurpose("");
          setEntityType("contact");
          setAudience(defaultAudience);
          create.reset();
          faults.show(new Map());
          setOpen(true);
        }}
      >
        {t("lists.newShortlist")}
      </Button>
      <ConfirmModal
        open={open}
        onClose={() => setOpen(false)}
        intent="form"
        title={t("lists.newShortlistTitle")}
        confirmLabel={t("lists.create")}
        bodyRef={faultsRoot}
        pending={create.isPending}
        error={refusalSentences(create.error, t, labels).rest}
        onConfirm={() => {
          if (faults.show(blankRequired(locale, { name: [nameLabel, name] }))) {
            return;
          }
          const from = fromHere();
          create.mutate(
            {
              name: name.trim(),
              purpose: purpose.trim(),
              entityType,
              listType: "static",
              sharing: audience.sharing,
              teamId: audience.sharing === "team" ? audience.teamId : null,
            },
            {
              onSuccess: (list) => {
                setOpen(false);
                from.navigate({ screen: "lists", id: list.id });
              },
              onError: (error) =>
                faults.show(refusalSentences(error, t, labels).byField),
            },
          );
        }}
      >
        <Field label={nameLabel} required error={faults.of("name")}>
          {(control) => (
            <TextInput
              {...control}
              value={name}
              onChange={(event) => {
                setName(event.target.value);
                faults.edited("name");
              }}
            />
          )}
        </Field>
        <Field label={t("lists.recordTypeLabel")}>
          {(control) => (
            <Select
              {...control}
              value={entityType}
              onChange={(next) => setEntityType(next as ListRecordType)}
              options={LIST_RECORD_TYPES.map((type) => ({
                value: type,
                label: t(labelFor(RECORD_TYPE_LABEL, type)),
              }))}
            />
          )}
        </Field>
        <Field label={purposeLabel} error={faults.of("purpose")}>
          {(control) => (
            <Textarea
              {...control}
              value={purpose}
              onChange={(event) => {
                setPurpose(event.target.value);
                faults.edited("purpose");
              }}
            />
          )}
        </Field>
        <ListAudienceFields
          value={audience}
          onChange={setAudience}
          ownerIsReader
        />
      </ConfirmModal>
    </>
  );
}

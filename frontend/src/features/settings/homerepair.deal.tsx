// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import { Field } from "../../design-system/field";
import { SettingRow } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useDeal } from "../../lib/dealread";

type Task = components["schemas"]["HomeRepairTask"];
type Correction = components["schemas"]["HomeRepairCorrection"];

const correctionLabels: Record<Correction["correction"], MessageKey> = {
  deal_close_date: "homeRepair.correction.closeDate",
  deal_probability: "homeRepair.correction.probability",
  deal_amount: "homeRepair.correction.amount",
  stage_move: "homeRepair.correction.stage",
};

/** The day the review starts reading mail from; a deal review needs one. */
export function DealSinceField({
  value,
  onChange,
}: Readonly<{ value: string; onChange: (day: string) => void }>) {
  const t = useT();
  return (
    <Field
      label={t("homeRepair.dealSince")}
      hint={t("homeRepair.dealSinceHint")}
    >
      {(control) => (
        <DateInput
          {...control}
          value={isoOrBlank(value)}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </Field>
  );
}

/**
 * One deal of a reviewed re-run, then what it would change: each correction on
 * its own row, marked as written by the review or only shown to the owner.
 */
export function RepairDeal({
  task,
  reason,
  action,
}: Readonly<{ task: Task; reason: string; action: string }>) {
  const t = useT();
  const deal = useDeal(task.id);
  return (
    <>
      <SettingRow
        label={deal.data?.name || t("homeRepair.unnamed")}
        description={reason}
        value={action}
        control={null}
      />
      {task.corrections?.map((correction) => (
        <SettingRow
          key={correction.correction}
          label={t(correctionLabels[correction.correction])}
          description={t(
            correction.applies
              ? "homeRepair.correction.applies"
              : "homeRepair.correction.shown",
          )}
          // A stage move names its target by id, so the row only says one is proposed.
          value={
            correction.correction === "stage_move"
              ? t("homeRepair.correction.stageValue")
              : correction.value
          }
          control={null}
        />
      ))}
    </>
  );
}

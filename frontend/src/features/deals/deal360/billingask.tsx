import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { ifMatch, requireVersion } from "../../../api/version";
import { Button } from "../../../design-system/atoms";
import { ErrorLine } from "../../../design-system/errorline";
import { useT } from "../../../i18n";
import { dealRecordKeys } from "../../../lib/activitykeys";
import { unwrap } from "../../../lib/problem";
import { readStored, STORAGE_KEYS, writeStored } from "../../../lib/storage";
import type { PendingAdvance } from "./confirmadvance";
import { asksBilling, useWinBilling } from "./winbilling";

export function BillingAsk({
  deal,
  stage,
  reader,
  disabled,
}: Readonly<{
  deal: components["schemas"]["Deal"];
  stage?: PendingAdvance["toStage"];
  reader?: string;
  disabled: boolean;
}>) {
  if (
    disabled ||
    !reader ||
    !stage ||
    !asksBilling(stage, deal.work_starts_on) ||
    deal.masked_fields?.includes("work_starts_on")
  )
    return null;
  const member = `${reader}:${deal.id}`;
  return (
    <CurrentAsk
      key={`${member}:${deal.version}`}
      member={member}
      pending={{ dealId: deal.id, version: deal.version, toStage: stage }}
    />
  );
}

function CurrentAsk({
  member,
  pending,
}: Readonly<{ member: string; pending: PendingAdvance }>) {
  const key = { family: STORAGE_KEYS.billingLater, member };
  const [later, setLater] = useState(() => readStored(key) === "yes");
  const billing = useWinBilling(later ? null : pending);
  const t = useT();
  const client = useQueryClient();
  const save = useMutation({
    mutationFn: async ({
      dealId,
      version,
      answer,
    }: Pick<PendingAdvance, "dealId" | "version"> & {
      answer: typeof billing.answer;
    }) =>
      unwrap(
        await api.PATCH("/deals/{id}", {
          params: { path: { id: dealId }, ...ifMatch(requireVersion(version)) },
          body: {
            work_starts_on: answer.workStartsOn,
            billing_model: answer.billingModel,
            billing_months: answer.billingMonths,
            confirmed_billing_total_minor: answer.confirmedBillingTotalMinor,
          },
        }),
        t,
      ),
    onError: () =>
      client.invalidateQueries({ queryKey: ["deal", pending.dealId] }),
    onSuccess: (deal) => {
      client.setQueryData(["deal", deal.id], deal);
      for (const queryKey of [
        ...dealRecordKeys(deal.id),
        ["win-commercial", deal.id],
        ["deals"],
      ])
        void client.invalidateQueries({ queryKey });
    },
  });
  if (later || save.isSuccess) return null;
  return (
    <section aria-label={t("deals.winBillingModel")}>
      {billing.fields}
      <ErrorLine error={save.error} />
      <Button
        variant="primary"
        pending={save.isPending}
        reason={billing.refusal}
        onClick={() => save.mutate({ ...pending, answer: billing.answer })}
      >
        {t("record.save")}
      </Button>
      <Button
        variant="ghost"
        disabled={save.isPending}
        onClick={() => {
          writeStored(key, "yes");
          setLater(true);
        }}
      >
        {t("deals.billingSkip")}
      </Button>
    </section>
  );
}

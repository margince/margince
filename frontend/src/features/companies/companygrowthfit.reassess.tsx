import { hashKey, useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { GROWTH_FIT_KEY, reassessGrowthFit } from "./companygrowthfit.query";

type GrowthFit = components["schemas"]["CompanyGrowthFit"];

type Reassessed = Readonly<{
  companyId: string;
  changed: boolean;
  band: GrowthFit["band"];
  present: number;
  expected: number;
}>;

// Says what a press did. The same inputs give the same reading, and a card that
// only moves its date reads as a press that did nothing.
export function useReassess(companyId: string) {
  const queryClient = useQueryClient();
  const [outcome, setOutcome] = useState<Reassessed | null>(null);
  const reassess = useMutation({
    mutationFn: (asked: Readonly<{ companyId: string }>) =>
      reassessGrowthFit(asked.companyId),
    onMutate: () => setOutcome(null),
    onSuccess: async (data, asked) => {
      const key = [...GROWTH_FIT_KEY, asked.companyId];
      // A background read started before the press would land after this
      // write and put the older reading back.
      await queryClient.cancelQueries({ queryKey: key });
      const before = queryClient.getQueryData<GrowthFit>(key);
      const { present, expected } = data.data_completeness;
      setOutcome({
        companyId: asked.companyId,
        changed: !before || readingKey(before) !== readingKey(data),
        band: data.band,
        present,
        expected,
      });
      queryClient.setQueryData(key, data);
    },
  });
  // A chapter kept across a move to another company must not carry the first
  // company's outcome.
  const own = reassess.variables?.companyId === companyId;
  return {
    reassess: () => reassess.mutate({ companyId }),
    pending: own && reassess.isPending,
    error: own ? reassess.error : null,
    outcome: outcome?.companyId === companyId ? outcome : null,
  };
}

// The time and author of a run change on every press. The reading is the
// rest, so "unchanged" means the chapter shows the same thing.
function readingKey(fit: GrowthFit): string {
  const { generated_at, generated_by, served_from, ...reading } = fit;
  return hashKey([reading]);
}

export function ReassessOutcome({
  outcome,
  bandLabel,
}: Readonly<{ outcome: Reassessed; bandLabel: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const values = {
    band: bandLabel,
    present: formatNumber(outcome.present, locale),
    expected: formatNumber(outcome.expected, locale),
  };
  return (
    <p className="t-caption">
      {outcome.changed
        ? t("co.growthFit.reassessedChanged", values)
        : t("co.growthFit.reassessedSame", values)}
    </p>
  );
}

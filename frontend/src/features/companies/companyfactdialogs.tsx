// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { factFieldLabelKey } from "../../lib/factview";
import { problemMessageOf } from "../../lib/problem";
import type { Asked, FactActs, FactAsks } from "./companyfactacts";
import { factWords } from "./companyfactparts";
import { CorrectClaimDialog, factClaim } from "./evidenceverdict";

type Company = components["schemas"]["Company"];

/** The correction and the removal that the acts of one chapter ask for. */
export function FactDialogs({
  company,
  acts,
  asks,
}: Readonly<{ company: Company; acts: FactActs; asks: FactAsks }>) {
  const { correcting, removing } = asks;
  return (
    <>
      {correcting && (
        <CorrectClaimDialog
          open={asks.correctOpen}
          company={{ id: company.id, is_anchor: company.is_anchor ?? false }}
          ruled={factClaim(company.id, correcting)}
          onClose={asks.onCorrectClosed}
          onCorrected={() => asks.onCorrected(correcting)}
        />
      )}
      {removing && (
        <RemoveFactsDialog
          open={asks.removeOpen}
          asked={removing}
          pending={removing.facts.some((fact) => acts.busy.has(fact.id))}
          error={
            removing.ticked
              ? undefined
              : acts.refused.get(removing.facts[0]?.id ?? "")
          }
          onClose={() => asks.onRemoveClosed(removing)}
          onConfirm={() => asks.onRemoveConfirmed(removing)}
        />
      )}
    </>
  );
}

function RemoveFactsDialog({
  open,
  asked,
  pending,
  error,
  onClose,
  onConfirm,
}: Readonly<{
  open: boolean;
  asked: Asked;
  pending: boolean;
  error: unknown;
  onClose: () => void;
  onConfirm: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const count = asked.facts.length;
  const [first] = asked.facts;
  const several = count > 1;
  const words = { count: formatNumber(count, locale) };
  return (
    <ConfirmModal
      open={open}
      onClose={onClose}
      title={
        several
          ? plural("co.facts.removeManyTitle", count, words)
          : t("co.facts.removeTitle")
      }
      confirmLabel={
        several
          ? plural("co.facts.removeManyConfirm", count, words)
          : t("co.facts.removeConfirm")
      }
      confirmVariant="danger"
      pending={pending}
      error={error ? problemMessageOf(error, t) : undefined}
      onConfirm={onConfirm}
    >
      <p className="co-fact-ask">
        {several || !first
          ? t("co.facts.removeManyAsk")
          : t("co.facts.removeAsk", {
              field: t(factFieldLabelKey(first.field)),
              value: factWords(first, locale),
            })}
      </p>
    </ConfirmModal>
  );
}

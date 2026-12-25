// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One deal Margince changed, as a card on Home. It holds the name and value,
// the changes on one line of steps, and the verbs that answer for them all.
// Only the card in hand is open.

import { EntityRef } from "../../components/entityref";
import { BundleUndo, bundleKinds } from "../../components/marginchanges";
import { AppLink } from "../../design-system/applink";
import { Badge, Card, Checkbox } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import {
  formatDayMonth,
  formatMoneyWhole,
  formatNumber,
} from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { ENTITY } from "../../lib/entity";
import type { HomeDoneDeal } from "../../lib/homedone";
import { shownUndoable } from "../../lib/marginchanges";
import { isOpenReceipt, receiptAuditId } from "../../lib/receiptstate";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { ChangeRow, ChangeWhat } from "./brief.doneforyou.change";

/**
 * The deal's bundle for an Undo: the changes the server still allows and the
 * list shows as open. An older server names no undoable subset.
 */
export function undoableBundle(deal: HomeDoneDeal): HomeDoneDeal | undefined {
  const shown = new Set(
    deal.receipts
      .filter(isOpenReceipt)
      .map(receiptAuditId)
      .filter((id): id is string => id !== undefined),
  );
  const audits = shownUndoable(deal, shown);
  return audits.length > 0 ? { ...deal, audit_log_ids: audits } : undefined;
}

export function DealCard({
  deal,
  currency,
  current,
  open,
  onOpen,
  asOf,
  pick,
}: Readonly<{
  deal: HomeDoneDeal;
  /** The currency the read counts deal values in. */
  currency: string;
  current?: boolean;
  open: boolean;
  onOpen: (open: boolean) => void;
  asOf: string | undefined;
  /** The tick that puts the deal in the Undo of many, where one is offered. */
  pick?: Readonly<{ on: boolean; onChange: (on: boolean) => void }>;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const newest = deal.receipts[0];
  const total = deal.receipts.length + deal.unloaded;
  const value =
    deal.value_base_minor !== undefined
      ? formatMoneyWhole(deal.value_base_minor, currency, locale)
      : undefined;
  return (
    <li>
      <Card as="article" className="brief-done-deal">
        {/* The name and the tick sit beside the summary, not in it: a link or a
            checkbox inside the toggle is a control inside a control. */}
        <div className="brief-done-fold-wrap">
          <span className="brief-done-name" aria-current={current || undefined}>
            {pick && (
              <Checkbox
                className="brief-done-pick"
                checked={pick.on}
                onChange={(event) => pick.onChange(event.target.checked)}
                label={
                  <span className="sr-only">
                    {t("brief.done.pick", { name: deal.deal_name })}
                  </span>
                }
              />
            )}
            <EntityRef kind="deal" id={deal.deal_id} name={deal.deal_name} />
          </span>
          <Disclosure
            className="brief-done-fold"
            open={open}
            onToggle={onOpen}
            summary={
              <span className="brief-done-meta">
                <span className="sr-only">{deal.deal_name}</span>
                <span className="brief-done-chips">
                  {value && <Badge>{value}</Badge>}
                  {total > 1 && (
                    <Badge>
                      {plural("brief.done.changeCount", total, {
                        count: formatNumber(total, locale),
                      })}
                    </Badge>
                  )}
                </span>
                {!open && newest && (
                  <time
                    className="t-caption brief-done-latest"
                    dateTime={newest.occurred_at}
                  >
                    {formatDayMonth(newest.occurred_at, locale, zone)}
                  </time>
                )}
              </span>
            }
          >
            <ol
              className="brief-done-changes"
              aria-label={t("brief.done.steps")}
            >
              {deal.receipts.map((receipt) => (
                <ChangeRow
                  showHeadline={open}
                  key={receipt.id}
                  receipt={receipt}
                  asOf={asOf}
                />
              ))}
            </ol>
            {deal.unloaded > 0 && (
              <p className="t-caption">
                <AppLink href={routeHash(ENTITY.deal.route(deal.deal_id))}>
                  {plural("brief.done.viewChanges", deal.unloaded, {
                    count: formatNumber(deal.unloaded, locale),
                  })}
                </AppLink>
              </p>
            )}
            <DealVerbs deal={deal} />
          </Disclosure>
        </div>
        {!open && newest && (
          <VoiceBlock>
            <Voice inline>
              <ChangeWhat receipt={newest} />
            </Voice>
          </VoiceBlock>
        )}
        {deal.receipts.length === 0 && deal.unloaded > 0 && (
          <VoiceBlock>
            <Voice inline>{bundleKinds(deal.kinds, t)}</Voice>
          </VoiceBlock>
        )}
      </Card>
    </li>
  );
}

/** The deal's own Undo: every change listed above that the server allows. */
function DealVerbs({ deal }: Readonly<{ deal: HomeDoneDeal }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const bundle = undoableBundle(deal);
  const count = bundle?.audit_log_ids.length ?? 0;
  if (!bundle || count <= 1) return null;
  return (
    <div className="brief-done-verbs">
      <BundleUndo
        bundles={[bundle]}
        label={plural("brief.done.undoChanges", count, {
          count: formatNumber(count, locale),
        })}
      />
    </div>
  );
}

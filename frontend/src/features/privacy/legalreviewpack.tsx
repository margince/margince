// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One review's pack: the deal as it stood at the request, built from the deal
// so nobody briefs legal by hand. A document is listed only when this reader
// can open it, and opens through the file's own gate.

import { EntityRef } from "../../components/entityref";
import { LegalReviewStatusBadge } from "../../components/legalreviewstatus";
import { EmptyState } from "../../design-system/atoms";
import { FieldGrid, FieldRow } from "../../design-system/fieldgrid";
import { FileChip } from "../../design-system/filechip";
import { Panel, PanelBody, PanelRow } from "../../design-system/panel";
import { lineBillingPhrase } from "../../format/billingphrase";
import { middayInstant } from "../../format/calendarday";
import {
  formatBytes,
  formatDate,
  formatDateTime,
  formatMoneyOrAbsent,
  formatNumber,
  ordinalNumber,
} from "../../format/format";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import type { LegalReview } from "../../lib/legalreviews.queries";
import { useViewerZone } from "../../lib/viewerzone";

type Packet = LegalReview["packet"];
type PacketDocument = Packet["documents"][number];

/** A calendar day (`2026-11-01`) in the reader's words. */
export function calendarDayLabel(
  day: string,
  locale: Locale,
  zone: string,
): string {
  return formatDate(middayInstant(day, zone), locale, zone);
}

const CATEGORY_LABEL: Readonly<Record<PacketDocument["category"], MessageKey>> =
  {
    contract: "legalReview.docCategory.contract",
    offer: "legalReview.docCategory.offer",
    legal: "legalReview.docCategory.legal",
  };

const STATE_LABEL: Readonly<Record<PacketDocument["doc_state"], MessageKey>> = {
  draft: "legalReview.docState.draft",
  current: "legalReview.docState.current",
  final: "legalReview.docState.final",
};

export function LegalReviewPack({ review }: Readonly<{ review: LegalReview }>) {
  const t = useT();
  const packet = review.packet;
  return (
    <>
      <PackFacts packet={packet} />
      <PackOffer packet={packet} />
      <PackDocuments packet={packet} />
      {packet.history.length > 0 && <PackHistory packet={packet} />}
      {review.earlier.length > 0 && (
        <Panel title={t("legalReview.earlier")}>
          {review.earlier.map((earlier) => (
            <PanelRow key={earlier.id} className="meta-row">
              <span className="meta-row-line t-caption">
                <LegalReviewStatusBadge status={earlier.status} />
                <EarlierWhen at={earlier.decided_at ?? earlier.created_at} />
              </span>
              {earlier.comments && (
                <span className="meta-row-entry t-body">
                  {t("legalReview.commentsShown", {
                    comments: earlier.comments,
                  })}
                </span>
              )}
            </PanelRow>
          ))}
        </Panel>
      )}
    </>
  );
}

function EarlierWhen({ at }: Readonly<{ at: string }>) {
  const readerZone = useViewerZone();
  const { locale } = useLocale();
  return <span>{formatDateTime(at, locale, readerZone)}</span>;
}

function PackFacts({ packet }: Readonly<{ packet: Packet }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const deal = packet.deal;
  return (
    <Panel title={t("legalReview.packTitle")}>
      <PanelBody>
        <FieldGrid>
          <FieldRow label={t("legalReview.packDeal")}>
            <EntityRef kind="deal" id={deal.id} name={deal.name} />
          </FieldRow>
          <FieldRow label={t("legalReview.packCompany")}>
            {deal.company_name ?? "—"}
          </FieldRow>
          <FieldRow label={t("legalReview.packValue")}>
            {formatMoneyOrAbsent(deal.amount_minor, deal.currency, locale)}
          </FieldRow>
          <FieldRow label={t("legalReview.packStage")}>
            {deal.stage_name ?? "—"}
          </FieldRow>
          <FieldRow label={t("legalReview.packClose")}>
            {deal.expected_close_date
              ? calendarDayLabel(deal.expected_close_date, locale, zone)
              : "—"}
          </FieldRow>
          <FieldRow label={t("legalReview.packOwner")}>
            {deal.owner_name ?? "—"}
          </FieldRow>
        </FieldGrid>
      </PanelBody>
    </Panel>
  );
}

type PacketOffer = NonNullable<Packet["offer"]>;
type PacketOfferLine = PacketOffer["lines"][number];

// The approval binds to every offer the buyer holds, so each one is shown.
function PackOffer({ packet }: Readonly<{ packet: Packet }>) {
  const t = useT();
  const binding = packet.binding ?? [];
  return (
    <>
      <Panel title={t("legalReview.packOffer")}>
        <PanelBody>
          {packet.offer ? (
            <OfferFields offer={packet.offer} />
          ) : (
            <EmptyState>{t("legalReview.packNoOffer")}</EmptyState>
          )}
        </PanelBody>
      </Panel>
      {binding.length > 0 && (
        <Panel title={t("legalReview.packBinding")}>
          {binding.map((offer) => (
            <PanelRow key={offer.id}>
              <OfferFields offer={offer} />
            </PanelRow>
          ))}
        </Panel>
      )}
    </>
  );
}

function OfferFields({ offer }: Readonly<{ offer: PacketOffer }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <FieldGrid>
      <FieldRow label={t("legalReview.offerNumber")}>
        {t("legalReview.offerRevision", {
          number: offer.offer_number,
          revision: ordinalNumber(offer.revision),
        })}
      </FieldRow>
      <FieldRow label={t("legalReview.offerTotal")}>
        {formatMoneyOrAbsent(offer.gross_minor, offer.currency, locale)}
      </FieldRow>
      {offer.valid_until && (
        <FieldRow label={t("legalReview.offerValidUntil")}>
          {calendarDayLabel(offer.valid_until, locale, zone)}
        </FieldRow>
      )}
      {offer.intro_text && (
        <FieldRow label={t("offer.introText")}>
          <span className="t-body">{offer.intro_text}</span>
        </FieldRow>
      )}
      {offer.lines.map((line, index) => (
        <FieldRow
          key={line.position}
          label={t("legalReview.offerLine", {
            number: ordinalNumber(index + 1),
          })}
        >
          {t("legalReview.offerLineText", {
            quantity: formatNumber(Number(line.quantity), locale),
            description: line.description,
            price: formatMoneyOrAbsent(
              line.unit_price_minor,
              offer.currency,
              locale,
            ),
          })}
          <LineTerms line={line} />
        </FieldRow>
      ))}
      {offer.terms_text && (
        <FieldRow label={t("legalReview.offerTerms")}>
          <span className="t-body">{offer.terms_text}</span>
        </FieldRow>
      )}
    </FieldGrid>
  );
}

// How long the buyer pays, and whether the line is only a proposal yet.
function LineTerms({ line }: Readonly<{ line: PacketOfferLine }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const billing = lineBillingPhrase(line, t, plural, locale);
  const discount = Number(line.discount_pct ?? 0);
  return (
    <>
      {discount !== 0 && (
        <div className="t-caption">
          {t("legalReview.offerLineDiscount", {
            rate: formatNumber(discount, locale),
          })}
        </div>
      )}
      {line.tax_rate != null && (
        <div className="t-caption">
          {t("legalReview.offerLineTax", {
            rate: formatNumber(Number(line.tax_rate), locale),
          })}
        </div>
      )}
      {billing && <div className="t-caption">{billing}</div>}
      {line.staged && (
        <div className="t-caption">{t("legalReview.offerLineStaged")}</div>
      )}
    </>
  );
}

function PackDocuments({ packet }: Readonly<{ packet: Packet }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <Panel title={t("legalReview.packDocuments")}>
      {packet.documents.length === 0 ? (
        <PanelBody>
          <EmptyState>{t("legalReview.packNoDocuments")}</EmptyState>
        </PanelBody>
      ) : (
        packet.documents.map((doc) => (
          <PanelRow key={doc.attachment_id} className="meta-row">
            <span className="meta-row-line t-caption">
              <span>{t(labelFor(CATEGORY_LABEL, doc.category))}</span>
              <span>{t(labelFor(STATE_LABEL, doc.doc_state))}</span>
            </span>
            <span className="meta-row-entry">
              {doc.available ? (
                <FileChip
                  href={`/v1/attachments/${doc.attachment_id}`}
                  filename={doc.title ?? doc.filename ?? ""}
                  size={
                    doc.byte_size == null
                      ? undefined
                      : formatBytes(doc.byte_size, locale)
                  }
                />
              ) : (
                <FileChip
                  filename={t(labelFor(CATEGORY_LABEL, doc.category))}
                  withheld={t("legalReview.docUnavailable")}
                />
              )}
            </span>
          </PanelRow>
        ))
      )}
    </Panel>
  );
}

function PackHistory({ packet }: Readonly<{ packet: Packet }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <Panel title={t("legalReview.packHistory")}>
      {packet.history.map((stage) => (
        <PanelRow key={`${stage.stage_name}-${stage.entered_at}`}>
          <span className="t-body">
            {t("legalReview.enteredStage", {
              stage: stage.stage_name,
              date: formatDateTime(stage.entered_at, locale, zone),
            })}
          </span>
        </PanelRow>
      ))}
    </Panel>
  );
}

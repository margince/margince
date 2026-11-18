import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { Button, Field, TextInput } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { MoneyInput } from "../../design-system/moneyinput";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  RecordPicker,
  type RecordPickerCandidate,
} from "../../design-system/recordpicker";
import { useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import {
  EMPTY_LINE_BILLING,
  type LineBilling,
  lineBillingBody,
  OfferLineBillingFields,
} from "./offerlinebilling";
import { NewLineRates } from "./offerlinerates";
import type {
  Offer,
  OfferLineItemInput,
  UpdateOfferLineItemRequest,
} from "./offers";
import { EditableLineTable, useLineRefusals } from "./offers.linetable";
import { useProductCandidateSearch } from "./products";
import { isUnnamedOtherUnit, storedUnitOf, UnitPicker } from "./productunit";

const EMPTY_NEW_LINE = {
  description: "",
  unit: { choice: "", other: "" },
  quantity: "",
  unit_price_minor: 0,
  discount_pct: "",
  tax_rate: "",
};

type NewLineState = typeof EMPTY_NEW_LINE;

// The line-item editor. Server-driven totals (P11) govern every mutation:
// add, edit and remove all return the full updated Offer, with line_items and
// net, tax and gross recomputed. This component only passes that response to
// queryClient.setQueryData(["offer", ...]). It never derives a money figure.
export function OfferLineEditor({ offer }: Readonly<{ offer: Offer }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const [newLine, setNewLine] = useState<NewLineState>(EMPTY_NEW_LINE);
  const [billing, setBilling] = useState<LineBilling>(EMPTY_LINE_BILLING);
  const [priceTouched, setPriceTouched] = useState(false);
  // Set by an Add with neither a price nor a product to take one from.
  const [priceMissing, setPriceMissing] = useState(false);
  const [priceRefused, setPriceRefused] = useState(false);
  // Remounts the price box after an add, so a free line's "0.00" goes too.
  const [added, setAdded] = useState(0);
  // Set by an Add that found "Other" with no unit typed; any unit change clears it.
  const [unitRefused, setUnitRefused] = useState(false);
  const [product, setProduct] = useState<RecordPickerCandidate | null>(null);
  const searchProducts = useProductCandidateSearch();
  const refusals = useLineRefusals();

  // Whether the Add line form cannot be sent yet; each refusal shows at its
  // own field, and a refused price box already says why.
  const refusesAdd = () => {
    if (isUnnamedOtherUnit(newLine.unit)) {
      setUnitRefused(true);
      return true;
    }
    if (!priceRefused && !priceTouched && !product) {
      setPriceMissing(true);
      return true;
    }
    return priceRefused;
  };

  const applyOffer = (updated: Offer) => {
    queryClient.setQueryData(["offer", offer.id], updated);
  };

  const addMutation = useMutation({
    mutationFn: async (input: OfferLineItemInput) => {
      return unwrap(
        await api.POST("/offers/{id}/line-items", {
          params: { path: { id: offer.id } },
          body: input,
        }),
      );
    },
    onSuccess: (data) => {
      applyOffer(data);
      setNewLine(EMPTY_NEW_LINE);
      setBilling(EMPTY_LINE_BILLING);
      setPriceTouched(false);
      setAdded((count) => count + 1);
      setProduct(null);
    },
  });

  // The contract declares no If-Match on updateOfferLineItem. Unlike the
  // header-level Offer PATCH, a line item's own `version` is not a
  // precondition the API accepts, and the generated client refuses one.
  const updateMutation = useMutation({
    mutationFn: async (variables: {
      lineItemId: string;
      patch: UpdateOfferLineItemRequest;
    }) => {
      return unwrap(
        await api.PATCH("/offers/{id}/line-items/{lineItemId}", {
          params: { path: { id: offer.id, lineItemId: variables.lineItemId } },
          body: variables.patch,
        }),
      );
    },
    onSuccess: (data, { lineItemId }) => {
      applyOffer(data);
      refusals.settle(lineItemId);
    },
    onError: (error, { lineItemId, patch }) => {
      refusals.refuse(lineItemId, Object.keys(patch), error);
    },
  });

  const removeMutation = useMutation({
    mutationFn: async (lineItemId: string) => {
      return unwrap(
        await api.DELETE("/offers/{id}/line-items/{lineItemId}", {
          params: { path: { id: offer.id, lineItemId } },
        }),
      );
    },
    onSuccess: (data, lineItemId) => {
      applyOffer(data);
      refusals.settle(lineItemId);
    },
    onError: (error, lineItemId) => {
      refusals.refuse(lineItemId, [], error);
    },
  });

  return (
    <Panel title={t("offer.lines")}>
      <PanelBody>
        <EditableLineTable
          offer={offer}
          refusals={refusals}
          onSave={(lineItemId, patch) =>
            updateMutation.mutate({ lineItemId, patch })
          }
          onRemove={(lineItemId) => removeMutation.mutate(lineItemId)}
          removing={removeMutation.isPending}
        />
      </PanelBody>
      {/* Its own body, so the seam divides the lines that exist from the one
          being written. */}
      <PanelBody>
        <span className="t-label">{t("offer.addLine")}</span>
        <div className="offers-new-line">
          <Field label={t("offer.description")}>
            {(control) => (
              <TextInput
                {...control}
                data-testid="new-line-description"
                className="offers-line-description"
                value={newLine.description}
                onChange={(event) =>
                  setNewLine((prev) => ({
                    ...prev,
                    description: event.target.value,
                  }))
                }
              />
            )}
          </Field>
          <Field
            label={t("offer.unit")}
            error={unitRefused ? t("product.unitOtherRequired") : undefined}
          >
            {(control) => (
              <UnitPicker
                id={control.id}
                testId="new-line-unit"
                blankLabel={t("offer.unitFromProduct")}
                value={newLine.unit}
                onChange={(unit) => {
                  setUnitRefused(false);
                  setNewLine((prev) => ({ ...prev, unit }));
                }}
              />
            )}
          </Field>
          <Field label={t("offer.quantity")}>
            {(control) => (
              <input
                {...control}
                data-testid="new-line-quantity"
                type="number"
                step="0.001"
                className="input offers-line-quantity"
                value={newLine.quantity}
                onChange={(event) =>
                  setNewLine((prev) => ({
                    ...prev,
                    quantity: event.target.value,
                  }))
                }
              />
            )}
          </Field>
          <Field
            label={t("offer.unitPrice")}
            error={priceMissing ? t("offer.unitPriceRequired") : undefined}
          >
            {(control) => (
              <MoneyInput
                {...control}
                key={added}
                data-testid="new-line-unit-price"
                currency={offer.currency}
                valueMinor={newLine.unit_price_minor}
                blankWhenZero={!priceTouched}
                onRefusedChange={setPriceRefused}
                onChangeMinor={(minor) => {
                  setPriceTouched(true);
                  setPriceMissing(false);
                  setNewLine((prev) => ({ ...prev, unit_price_minor: minor }));
                }}
              />
            )}
          </Field>
          <NewLineRates value={newLine} onChange={setNewLine} />
          <OfferLineBillingFields value={billing} onChange={setBilling} />
        </div>
        <div className="offers-new-line-product">
          <div className="field offers-product-field">
            <span className="t-label">{t("offer.pickProduct")}</span>
            <RecordPicker
              label={t("offer.pickProduct")}
              searchTargets={searchProducts}
              selected={product}
              onPick={(picked) => {
                setPriceMissing(false);
                setProduct(picked);
              }}
            />
            {product && (
              <p className="t-caption">
                {t("offer.pickProductConfirm", { name: product.name })}
              </p>
            )}
          </div>
          <Button
            variant="primary"
            data-testid="add-line"
            disabled={addMutation.isPending}
            className="offers-add-line"
            onClick={() => {
              if (refusesAdd()) {
                return;
              }
              addMutation.mutate({
                product_id: product?.id ?? undefined,
                description: newLine.description || undefined,
                unit:
                  storedUnitOf(newLine.unit.choice, newLine.unit.other) ||
                  undefined,
                quantity: Number(newLine.quantity),
                unit_price_minor: priceTouched
                  ? newLine.unit_price_minor
                  : undefined,
                discount_pct:
                  newLine.discount_pct === ""
                    ? undefined
                    : Number(newLine.discount_pct),
                tax_rate:
                  newLine.tax_rate === ""
                    ? undefined
                    : Number(newLine.tax_rate),
                ...lineBillingBody(billing),
              });
            }}
          >
            {t("offer.addLine")}
          </Button>
        </div>
        <ErrorLine error={addMutation.error} />
      </PanelBody>
    </Panel>
  );
}

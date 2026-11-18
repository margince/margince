import { useState } from "react";
import { TextInput } from "../../design-system/atoms";
import { MoneyInput } from "../../design-system/moneyinput";
import type { OfferLineItem, UpdateOfferLineItemRequest } from "./offers";
import { storedUnitOf, UnitPicker, unitChoiceOf } from "./productunit";

export function DescriptionCell({
  line,
  label,
  onSave,
}: Readonly<{
  line: OfferLineItem;
  label: string;
  onSave: (patch: UpdateOfferLineItemRequest) => void;
}>) {
  const [value, setValue] = useState(line.description);
  return (
    <TextInput
      aria-label={label}
      data-testid={`line-description-${line.id}`}
      className="offers-line-description"
      value={value}
      onChange={(event) => setValue(event.target.value)}
      onBlur={() => {
        if (value !== line.description) {
          onSave({ description: value });
        }
      }}
    />
  );
}

export function UnitCell({
  line,
  label,
  onSave,
}: Readonly<{
  line: OfferLineItem;
  label: string;
  onSave: (patch: UpdateOfferLineItemRequest) => void;
}>) {
  const [value, setValue] = useState(() => unitChoiceOf(line.unit));
  return (
    <UnitPicker
      label={label}
      testId={`line-unit-${line.id}`}
      value={value}
      onChange={(next, settled) => {
        setValue(next);
        // An "Other" with nothing typed yet names no unit, and the server
        // refuses a blank one.
        const unit = storedUnitOf(next.choice, next.other);
        if (settled && unit !== "" && unit !== line.unit) {
          onSave({ unit });
        }
      }}
    />
  );
}

// The shared numeric-line-field editor: position, quantity, discount and tax
// rate are all a local text buffer that commits a parsed number on blur.
// Blurring an emptied field restores the last saved value. Number("") is 0,
// not NaN, so without this guard, clearing a field to retype it would zero it
// the moment focus left the input.
export function NumericCell({
  value: savedValue,
  step,
  width,
  testId,
  label,
  onSave,
}: Readonly<{
  value: number;
  step: string;
  width: number;
  testId: string;
  label: string;
  onSave: (num: number) => void;
}>) {
  const [value, setValue] = useState(String(savedValue));
  return (
    <input
      aria-label={label}
      type="number"
      step={step}
      className="input"
      style={{ width }}
      data-testid={testId}
      value={value}
      onChange={(event) => setValue(event.target.value)}
      onBlur={() => {
        if (value.trim() === "") {
          setValue(String(savedValue));
          return;
        }
        const num = Number(value);
        if (!Number.isNaN(num) && num !== savedValue) {
          onSave(num);
        }
      }}
    />
  );
}

export function UnitPriceCell({
  line,
  currency,
  label,
  onSave,
}: Readonly<{
  line: OfferLineItem;
  currency: string;
  label: string;
  onSave: (patch: UpdateOfferLineItemRequest) => void;
}>) {
  const [minor, setMinor] = useState(line.unit_price_minor);
  return (
    <MoneyInput
      aria-label={label}
      data-testid={`line-unit-price-${line.id}`}
      className="offers-line-price"
      currency={currency}
      valueMinor={minor}
      onChangeMinor={setMinor}
      onBlur={() => {
        if (minor !== line.unit_price_minor) {
          onSave({ unit_price_minor: minor });
        }
      }}
    />
  );
}

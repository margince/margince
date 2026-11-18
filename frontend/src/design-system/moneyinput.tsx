import {
  type InputHTMLAttributes,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { parseTypedDecimal } from "../format/decimalinput";
import { formatNumber } from "../format/format";
import {
  minorUnitDigits,
  toMajorUnits,
  toMinorUnits,
} from "../format/minorunits";
import { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { TextInput } from "./atoms";
import { ErrorLine } from "./errorline";

// A thin wrapper around a text TextInput that displays and edits MAJOR units
// while emitting the MINOR units the API stores. Text, not type="number": a
// number box takes its decimal sign from the browser's language, so an English
// browser read "33,33" as 3333.
//
// The scale is the CURRENCY's, taken from format/minorunits. This used to
// assume two decimals, on the stated grounds that no caller needed a different
// count — which was true of the callers and false of the currencies: an offer
// priced in dong went to the server multiplied by a hundred, and the server had
// no way to tell that figure from a real one. So `currency` is required rather
// than defaulted; a component that silently assumes EUR is the same bug with a
// friendlier signature.
//
// The displayed text is its OWN state, not `(valueMinor / 100).toFixed(2)`
// recomputed on every render: a fully-derived display reformats after every
// keystroke (typing "1" then "2" for "12.50" renders "1.00" after the first
// keystroke, so the next keystroke lands on the already-rounded string
// instead of the one the user meant to extend). `lastCommittedMinor` tracks
// which minor value this input itself last emitted, so the resync effect
// below only snaps the text to the external value when it changes for a
// reason OTHER than this input's own typing (a different row's value
// swapped in, a reset) — never mid-edit.
export function MoneyInput({
  valueMinor,
  currency,
  onChangeMinor,
  onBlur,
  blankWhenZero = false,
  onClear,
  display,
  onFocus,
  onRefusedChange,
  ...rest
}: Readonly<
  Omit<InputHTMLAttributes<HTMLInputElement>, "value" | "onChange" | "type"> & {
    valueMinor: number;
    currency: string;
    onChangeMinor: (minor: number) => void;
    // Show an unpriced record as an EMPTY field rather than "0.00".
    //
    // Off by default, because an offer line always has a price and "0.00" is
    // the honest reading of a free one. On for a record that may simply not be
    // priced yet, where a pre-filled zero is a figure nobody entered — and one
    // a reader then types after, turning 5000 into 0.005000.
    blankWhenZero?: boolean;
    // Called when the reader empties the box, which then stays empty on blur.
    //
    // Opt-in, for a value that may legitimately be absent — a filter operand
    // the reader is taking back. Without it an emptied box keeps the last
    // amount, which is right for a priced record (see onChange below).
    onClear?: () => void;
    // The amount as the page writes money, shown while the box is not being
    // edited. Focus brings back the plain number, which is what a reader types.
    display?: (minor: number) => string;
    // Told on each keystroke whether the box holds text it cannot use, so a
    // form can refuse to send the last amount it did commit.
    onRefusedChange?: (refused: boolean) => void;
  }
>) {
  const t = useT();
  const { locale } = useLocale();
  const errorId = useId();
  const digits = minorUnitDigits(currency);
  const asText = (minor: number, forCurrency: string) =>
    blankWhenZero && minor === 0
      ? ""
      : toMajorUnits(minor, forCurrency).toFixed(minorUnitDigits(forCurrency));
  const [text, setText] = useState(() => asText(valueMinor, currency));
  const lastCommittedMinor = useRef(valueMinor);
  // Whether the reader's last edit emptied the box through onClear, so blur
  // leaves it empty rather than restoring the amount it held.
  const cleared = useRef(false);
  // The currency the text on screen is written in, tracked beside the amount
  // because the SCALE is part of what that text says: an offer switched from
  // EUR to VND holds the same minor integer and must not keep showing the euro
  // reading of it.
  const lastRenderedCurrency = useRef(currency);

  useEffect(() => {
    // Object.is, not ===: a refused amount travels as NaN, and NaN === NaN is
    // false, so the parent echoing our own NaN back read as an external change
    // and snapped the buffer mid-edit — the one thing this guard exists to
    // prevent.
    if (
      Object.is(valueMinor, lastCommittedMinor.current) &&
      currency === lastRenderedCurrency.current
    ) {
      return;
    }
    // Inlined rather than through asText: a function created each render is a
    // dependency this effect must not have — listing it re-runs the resync on
    // every render and snaps the text mid-edit, which is the whole thing
    // lastCommittedMinor exists to prevent.
    setText(
      blankWhenZero && valueMinor === 0
        ? ""
        : toMajorUnits(valueMinor, currency).toFixed(minorUnitDigits(currency)),
    );
    lastCommittedMinor.current = valueMinor;
    lastRenderedCurrency.current = currency;
  }, [valueMinor, currency, blankWhenZero]);

  const [editing, setEditing] = useState(false);
  // Why the text on screen is not the amount, shown once the reader leaves
  // the box; the text itself stays so they can correct it.
  const [refusal, setRefusal] = useState<MessageKey | null>(null);
  if (display && !editing && text !== "" && refusal === null) {
    return (
      <TextInput
        {...rest}
        type="text"
        inputMode="decimal"
        value={display(lastShownMinor(text, valueMinor, currency))}
        // Only focus brings a key press here, and focus has already swapped
        // this face for the editor.
        onChange={() => setEditing(true)}
        onFocus={(event) => {
          setEditing(true);
          onFocus?.(event);
        }}
      />
    );
  }
  const describedBy = [rest["aria-describedby"], refusal ? errorId : undefined]
    .filter(Boolean)
    .join(" ");
  return (
    <>
      <TextInput
        type="text"
        inputMode="decimal"
        value={text}
        onFocus={(event) => {
          setEditing(true);
          onFocus?.(event);
        }}
        onChange={(event) => {
          // A box that started empty has no display face to focus through.
          setEditing(true);
          setRefusal(null);
          setText(event.target.value);
          // An empty buffer is never committed as 0: the last amount stands,
          // so a priced record cannot be emptied by deleting its text.
          if (event.target.value.trim() === "") {
            onRefusedChange?.(false);
            if (onClear) {
              cleared.current = true;
              onClear();
            }
            return;
          }
          const minor = minorOf(event.target.value, currency);
          onRefusedChange?.(typeof minor !== "number");
          if (typeof minor === "number") {
            cleared.current = false;
            lastCommittedMinor.current = minor;
            onChangeMinor(minor);
          }
        }}
        onBlur={(event) => {
          const minor =
            text.trim() === ""
              ? lastCommittedMinor.current
              : minorOf(text, currency);
          if (typeof minor === "number") {
            setText(
              cleared.current
                ? ""
                : asText(lastCommittedMinor.current, currency),
            );
          } else {
            setRefusal(minor.refused);
          }
          setEditing(false);
          onBlur?.(event);
        }}
        {...rest}
        aria-invalid={refusal ? true : rest["aria-invalid"]}
        aria-describedby={describedBy || undefined}
      />
      {refusal && (
        <ErrorLine id={errorId}>
          {t(refusal, { currency, digits: formatNumber(digits, locale) })}
        </ErrorLine>
      )}
    </>
  );
}

// The minor amount a typed text names, or why it names none. Nothing is
// rounded: a figure finer than the currency, or past the exact-integer range,
// is refused, so what is stored is always what was typed.
function minorOf(
  text: string,
  currency: string,
): number | Readonly<{ refused: MessageKey }> {
  const parsed = parseTypedDecimal(text);
  if ("refused" in parsed) {
    return {
      refused:
        parsed.refused === "grouping"
          ? "moneyInput.grouping"
          : "moneyInput.notNumber",
    };
  }
  const digits = minorUnitDigits(currency);
  if (exceedsPrecision(parsed.value, digits)) {
    return {
      refused: digits === 0 ? "moneyInput.noDecimals" : "moneyInput.decimals",
    };
  }
  // toMinorUnits answers NaN only past the exact-integer range here.
  const minor = toMinorUnits(parsed.value, currency);
  return Number.isNaN(minor) ? { refused: "moneyInput.tooLarge" } : minor;
}

// The amount the display form names: what the text on screen says, so a
// figure held mid-edit is never shown as the stored one.
function lastShownMinor(text: string, valueMinor: number, currency: string) {
  const minor = minorOf(text, currency);
  return typeof minor === "number" ? minor : valueMinor;
}

// exceedsPrecision reports whether an amount needs finer division than its
// currency has, such as a half dong or a tenth of a cent. Measured on the
// value, by rounding to the currency's digits and asking whether it moved.
function exceedsPrecision(value: number, digits: number): boolean {
  return Number(value.toFixed(digits)) !== value;
}

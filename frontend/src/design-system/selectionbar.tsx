// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode, Ref } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural } from "../i18n";
import { Button } from "./button";
import { Select, type SelectProps } from "./select";
// The bar's rule sits with the table that drew it first.
import "./listtable.css";

/**
 * The bar a selection's count and verbs stand in. `ListTable` draws it in its
 * toolbar's row (`inToolbar`); a list that is not a table draws it over its rows.
 */
export function SelectionBar({
  inToolbar = false,
  barRef,
  children,
}: Readonly<{
  inToolbar?: boolean;
  barRef?: Ref<HTMLDivElement>;
  children: ReactNode;
}>) {
  return (
    /* aria-live and no role="region": the announcement is what this element is
       for, and aria-live delivers it on any element. The landmark did not — a
       region must be named to be worth anything, this one never was, and an
       anonymous landmark in the list costs a reader a stop that tells them
       nothing. */
    <div
      className={`lt-bulkbar arrival-focus${inToolbar ? " lt-bulkbar-row" : ""}`}
      ref={barRef}
      tabIndex={-1}
      aria-live="polite"
    >
      {children}
    </div>
  );
}

/** How many rows are ticked: the bar's subject, so it reads as body text. */
export function SelectionCount({ count }: Readonly<{ count: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <span className="lt-bulkcount">
      {plural("bulk.selected", count, { count: formatNumber(count, locale) })}
    </span>
  );
}

/**
 * A picker and the verb it arms, such as a new owner and Assign owner. The verb
 * is outlined until a value is picked. It never competes with the head's filled
 * verb for a press it cannot take yet.
 */
export function PickVerb({
  pick,
  verb,
  onPress,
  disabled = false,
  reasonId,
}: Readonly<{
  pick: SelectProps;
  verb: string;
  onPress: () => void;
  /** Refuses the press even once a value is picked, as while a write runs. */
  disabled?: boolean;
  /** Why the verb is refused; see `Button`'s `reasonId`. */
  reasonId?: string;
}>) {
  const armed = pick.value !== "";
  return (
    <>
      <Select {...pick} />
      <Button
        variant={armed ? "primary" : "ghost"}
        disabled={disabled || !armed}
        reasonId={reasonId}
        onClick={onPress}
      >
        {verb}
      </Button>
    </>
  );
}

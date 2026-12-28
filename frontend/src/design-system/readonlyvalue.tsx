// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { useT } from "../i18n";
import { Clock, Lock } from "./icons";
import "./readonlyvalue.css";
import { useDetailTooltip } from "./tooltip";

/**
 * A value the reader may not change, with the reason why on hover and on focus.
 *
 * A reason takes a tab stop, so a keyboard or touch reader reaches it too,
 * unless `tabStop` is false.
 * It stays the value's description while the tip is shut.
 * A `title` attribute reaches the pointer alone. With no reason the value is
 * plain text and takes no tab stop.
 */
export function ReadOnlyValue({
  reason,
  automatic = false,
  className,
  describedBy,
  testId,
  tabStop = true,
  children,
}: Readonly<{
  reason?: string;
  automatic?: boolean;
  /** False for a value in every row of a list, where a stop per row costs a keyboard reader a press each. */
  tabStop?: boolean;
  className?: string;
  /** The id of a reason already on the page, read in place of this one. */
  describedBy?: string;
  testId?: string;
  children: ReactNode;
}>) {
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(
    reason ?? "",
    tabStop,
  );
  const reasonId = useId();
  if (!reason) {
    return (
      <span
        className={className}
        aria-describedby={describedBy}
        data-testid={testId}
      >
        {children}
      </span>
    );
  }
  return (
    <>
      <span
        ref={ref}
        className={className ? `readonly-value ${className}` : "readonly-value"}
        data-testid={testId}
        {...trigger}
        aria-describedby={describedBy ?? reasonId}
      >
        {children}
        {tabStop &&
          !describedBy &&
          (automatic ? (
            <Clock aria-hidden="true" />
          ) : (
            <Lock aria-hidden="true" />
          ))}
        {tip}
      </span>
      {describedBy === undefined && (
        <span id={reasonId} hidden>
          {reason}
        </span>
      )}
    </>
  );
}

export function RecordedDate({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  if (!children) return null;
  return (
    <ReadOnlyValue automatic reason={t("record.createdAutomatically")}>
      {children}
    </ReadOnlyValue>
  );
}

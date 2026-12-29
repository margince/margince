// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * A control that refuses its press. `disabled` leaves the tab order;
 * `aria-disabled` stays in it, so a reader can hear or read why.
 */
const REFUSED = ':disabled, [aria-disabled="true"]';

/** Whether a press on this control does anything. */
export function takesPress(control: Element): boolean {
  return !control.matches(REFUSED);
}

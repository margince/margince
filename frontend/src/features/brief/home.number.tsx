// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { groupedPhone } from "../../format/contacturi";

/**
 * The number beside a call control as text to read out or copy, where the
 * computer has no phone app. A phone dials from the control, so the number is
 * not drawn there (home.css). The server leaves the number out when the reader
 * may not see it.
 */
export function HomeNumber({ phone }: Readonly<{ phone?: string | null }>) {
  if (!phone) return null;
  return <span className="home-number t-num">{groupedPhone(phone)}</span>;
}

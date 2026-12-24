// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../i18n";
import { StatusBadge } from "./statusbadge";

/** Takes the place of a message's reply status while its thread is hidden. */
export function HiddenMailBadge() {
  const t = useT();
  return <StatusBadge kind="neutral" label={t("hiddenMail.badge")} />;
}

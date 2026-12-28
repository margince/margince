// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Mail, Phone } from "../../design-system/icons";
import { ReachEmail } from "../../design-system/reachemail";
import type { DetailRow } from "../../design-system/recorddetails";
import type { useT } from "../../i18n";
import type { Lead } from "./leads";

export function isBlank(value: string | null | undefined): boolean {
  return !value?.trim();
}

// The address as the door to writing to the lead.
export function EmailValue({ lead }: Readonly<{ lead: Lead }>) {
  return (
    <ReachEmail
      address={lead.email ?? ""}
      record={{ entityType: "lead", entityId: lead.id }}
      readOnly={Boolean(lead.archived_at)}
    />
  );
}

// One row each, led by its glyph, as on every record.
export function reachRows(
  lead: Lead,
  t: ReturnType<typeof useT>,
  values: Readonly<{ email: ReactNode; phone: ReactNode }>,
): DetailRow[] {
  return [
    {
      key: "email",
      term: t("create.email"),
      icon: <Mail />,
      empty: isBlank(lead.email),
      value: values.email,
    },
    {
      key: "phone",
      term: t("create.phone"),
      icon: <Phone />,
      empty: isBlank(lead.phone),
      value: values.phone,
    },
  ];
}

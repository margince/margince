// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { ActionGlyph } from "../design-system/actionicons";
import { AppLink } from "../design-system/applink";
import { useT } from "../i18n";
import { contactQuery } from "../lib/contact.queries";
import { routeHash } from "../lib/router";

/**
 * The way to the contact that already holds a typed address, by name once
 * their record is read. Until then, or if it cannot be read, it names none.
 */
export function ExistingContactLink({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const name = useQuery(contactQuery(id)).data?.full_name?.trim();
  return (
    <AppLink
      className="link-button create-view-existing"
      href={routeHash({ screen: "contacts", id })}
    >
      {name ? t("contact.duplicate.open", { name }) : t("dedupe.viewExisting")}
      <ActionGlyph action="open" />
    </AppLink>
  );
}

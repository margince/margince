// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../design-system/applink";
import { Button } from "../design-system/atoms";
import { useActionGlyph } from "../design-system/menurows";
import { useT } from "../i18n";
import { IMPORT_ID } from "../lib/importpage";
import { routeHash } from "../lib/router";
import { hashWithParams, useUrlParams } from "../lib/urlstate";
import { useActionRefusal } from "../lib/writerefusal";

/** The address dial that names the company an import files its new contacts under. */
export const VCARD_COMPANY_DIAL = "company";

/**
 * Why this seat is refused the vCard import, or undefined when it is not. The
 * import writes a new contact or updates the one a card matches, so it asks
 * both grants (contacts/vcardimport.go).
 */
export function useVCardImportRefusal(): string | undefined {
  const create = useActionRefusal({ object: "contact", action: "create" });
  const update = useActionRefusal({ object: "contact", action: "update" });
  return create ?? update;
}

/** The Contacts list's address with the import drawer open over it. */
export const VCARD_IMPORT_HREF = routeHash({
  screen: "contacts",
  id: IMPORT_ID,
});

/**
 * The link the Contacts list follows to import address cards. A handed-over
 * card is first-party data, because the contact gave it, which justifies
 * storing their details. A human pressing this link makes the import write
 * rather than stage. So the verb lives on the contact list beside the other
 * ways a contact comes to exist, not in a settings page.
 */
export function VCardImportAction({
  refusalId,
}: Readonly<{
  // The page's sentence saying why the import is refused, when it is.
  refusalId?: string;
}>) {
  const t = useT();
  // The list's dials ride along, so the list behind the drawer stays as narrowed.
  const [dials] = useUrlParams();
  const menuGlyph = useActionGlyph("importContacts");
  if (refusalId !== undefined) {
    return (
      <Button
        action="importContacts"
        reasonId={refusalId}
        data-testid="vcard-import"
      >
        {t("vcardImport.action")}
      </Button>
    );
  }
  return (
    <AppLink
      className="btn btn-ghost"
      data-testid="vcard-import"
      href={hashWithParams(VCARD_IMPORT_HREF, dials)}
    >
      {menuGlyph}
      {t("vcardImport.action")}
    </AppLink>
  );
}

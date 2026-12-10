// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Users } from "lucide-react";
import { NewContactAction } from "../../components/newcontact";
import { VCardImportAction } from "../../components/vcardimportlink";
import { Button } from "../../design-system/button";
import type { EmptyAction } from "../../design-system/listtable";
import { useT } from "../../i18n";
import { CREATE_ID } from "../../lib/createpage";
import { navigateReplacing } from "../../lib/router";
import { currentParams } from "../../lib/urlstate";

// The Contacts list's create, filled in its head and opened by its address.
export function ContactCreateAction({
  startCreating = false,
  refusalId,
}: Readonly<{
  startCreating?: boolean;
  // The list's one sentence saying why a refused create is refused.
  refusalId?: string;
}>) {
  return (
    <NewContactAction
      listCreate={{ open: startCreating }}
      refusalId={refusalId}
      primary
    />
  );
}

// The first-run list's verbs, only those the seat may take. New contact goes
// to the list's create address, as `C` does, which opens the head's form.
export function useContactsEmptyAction(
  mayCreate: boolean,
  mayImport: boolean,
): EmptyAction | undefined {
  const t = useT();
  if (!mayCreate && !mayImport) return undefined;
  return {
    glyph: Users,
    verb: (
      <>
        {mayCreate && (
          <Button
            onClick={() =>
              navigateReplacing(
                { screen: "contacts", id: CREATE_ID },
                currentParams(),
              )
            }
          >
            {t("create.contact")}
          </Button>
        )}
        {mayImport && <VCardImportAction />}
      </>
    ),
  };
}

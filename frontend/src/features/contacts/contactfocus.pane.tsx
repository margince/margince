// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ErrorLine } from "../../design-system/errorline";
import { FocusCardSkeleton } from "../../design-system/focuscard";
import { contactTabRoute } from "../../lib/contacttab";
import { navigate } from "../../lib/router";
import { useContact360 } from "./contact360";
import { ContactFocusCard } from "./contactfocus";

/** The contact's Focus card as its Overview draws it, without a verb.
 *  A door on it opens that tab of the contact's page. */
export function ContactFocusPane({ id }: Readonly<{ id: string }>) {
  const view = useContact360(id);
  if (view.isError) return <ErrorLine error={view.error} standing />;
  if (!view.data) return <FocusCardSkeleton />;
  return (
    <ContactFocusCard
      view={view.data}
      // No verb is drawn, so no moment action is ever asked for.
      onAction={() => undefined}
      onOpenTab={(tab) => navigate(contactTabRoute(id, tab))}
      verbs={false}
    />
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ErrorLine } from "../../design-system/errorline";
import { FocusCardSkeleton } from "../../design-system/focuscard";
import { contactTabRoute } from "../../lib/contacttab";
import { navigate } from "../../lib/router";
import { useContact360 } from "./contact360";
import { ContactFocusCard } from "./contactfocus";

/** The readings of the contact's Focus card; the surface around it says the
 *  contact's state. A door on it opens that tab of the contact's page. */
export function ContactFocusPane({
  id,
  part = "readings",
}: Readonly<{ id: string; part?: "readings" | "prose" }>) {
  const view = useContact360(id);
  if (view.isError) return <ErrorLine error={view.error} standing />;
  if (!view.data) return <FocusCardSkeleton prose={part === "prose"} />;
  return (
    <ContactFocusCard
      view={view.data}
      // The readings draw no verb, so no moment action is ever asked for.
      onAction={() => undefined}
      onOpenTab={(tab) => navigate(contactTabRoute(id, tab))}
      part={part}
    />
  );
}

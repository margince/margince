// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { FocusCardSkeleton } from "./design-system/focuscard";
import { lazy } from "./i18n/lazy";
import {
  type RecordFocusCard,
  type RecordFocusCardProps,
  RecordFocusCardProvider,
} from "./lib/recordfocuscard";

const DealFocusPane = lazy<{ id: string }>(async () => ({
  default: (await import("./features/deals/deal360/dealfocus.pane"))
    .DealFocusPane,
}));
const LeadFocusPane = lazy<{ id: string }>(async () => ({
  default: (await import("./features/leads/leadfocus.pane")).LeadFocusPane,
}));
const ContactFocusPane = lazy<{ id: string }>(async () => ({
  default: (await import("./features/contacts/contactfocus.pane"))
    .ContactFocusPane,
}));

const PANE = {
  deal: DealFocusPane,
  lead: LeadFocusPane,
  contact: ContactFocusPane,
} as const;

// A render function the pane calls, not a component it draws, so it holds no
// hooks; the lazy panes hold them.
const FOCUS: RecordFocusCard = ({ kind, id }: RecordFocusCardProps) => {
  const Pane = PANE[kind];
  return (
    <Suspense fallback={<FocusCardSkeleton />}>
      <Pane key={`${kind}:${id}`} id={id} />
    </Suspense>
  );
};

export function RecordFocusCardHost({
  children,
}: Readonly<{ children: ReactNode }>) {
  return (
    <RecordFocusCardProvider focus={FOCUS}>{children}</RecordFocusCardProvider>
  );
}

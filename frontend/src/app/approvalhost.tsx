// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useCallback, useRef, useState } from "react";
import { lazy } from "../i18n/lazy";

const ApprovalDecisionDrawer = lazy(async () => ({
  default: (await import("../features/automations/approvaldrawer"))
    .ApprovalDecisionDrawer,
}));

import { APPROVAL_PARAM } from "../lib/approvalhref";
import { OpenApprovalProvider } from "../lib/openapproval";
import { useUrlParams } from "../lib/urlstate";

/** The shell's drawer for a decision opened from a record page under it. */
export function ApprovalHost({ children }: Readonly<{ children: ReactNode }>) {
  const [opened, setOpened] = useState<string | null>(null);
  // Focus goes back to whatever opened the drawer, which the host never sees.
  const opener = useRef<HTMLElement | null>(null);
  const openApproval = useCallback((approvalId: string) => {
    opener.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    setOpened(approvalId);
  }, []);
  return (
    <OpenApprovalProvider openApproval={openApproval}>
      {children}
      {/* Mounted only while open, so a closed drawer keeps no read. */}
      {opened !== null && (
        <Suspense fallback={null}>
          <ApprovalDecisionDrawer
            approvalId={opened}
            open
            onClose={() => setOpened(null)}
            returnFocusTo={() => opener.current}
          />
        </Suspense>
      )}
    </OpenApprovalProvider>
  );
}

const LinkedDrawer = lazy(async () => ({
  default: (await import("../features/automations/approvaldrawer"))
    .LinkedApprovalDrawer,
}));

/**
 * A link to one decision, from a notice or a receipt, opens it over Home. Once
 * opened it stays mounted, so closing it plays the drawer's exit.
 */
export function LinkedApprovalDrawer() {
  const [params] = useUrlParams();
  const [asked, setAsked] = useState(false);
  if (params.get(APPROVAL_PARAM) && !asked) setAsked(true);
  return asked ? (
    <Suspense fallback={null}>
      <LinkedDrawer />
    </Suspense>
  ) : null;
}

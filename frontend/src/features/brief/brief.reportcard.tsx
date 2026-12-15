// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { SheetSection } from "../../design-system/sheetsection";

/**
 * One section of a week's page: a head and a rule, no box (DESIGN.md "The
 * front page is one sheet"). A reading shares the head.
 */
export function ReportCard({
  title,
  aside,
  children,
}: Readonly<{
  title: string;
  aside?: ReactNode;
  children: ReactNode;
}>) {
  return (
    <SheetSection title={title} action={aside}>
      {children}
    </SheetSection>
  );
}

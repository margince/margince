// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Panel } from "../../design-system/panel";

/**
 * One section of the week as a pane with a flat head, as Today's are. Its name
 * and a reading share the head; what it lists sits on the pane's own rows.
 */
export function ReportCard({
  title,
  aside,
  footer,
  children,
}: Readonly<{
  title: string;
  aside?: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
}>) {
  return (
    <Panel flatHead title={title} titleAction={aside} footer={footer}>
      {children}
    </Panel>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Panel } from "../../design-system/panel";

/** One section of the week. Its name and a reading share the head. */
export function ReportCard({
  title,
  aside,
  footer,
  className,
  children,
}: Readonly<{
  title: string;
  aside?: ReactNode;
  footer?: ReactNode;
  className?: string;
  children: ReactNode;
}>) {
  return (
    <Panel
      flatHead
      title={title}
      titleAction={aside}
      footer={footer}
      className={className}
    >
      {children}
    </Panel>
  );
}

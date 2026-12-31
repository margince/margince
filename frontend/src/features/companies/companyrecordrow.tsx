// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Heading } from "../../design-system/heading";
import "./companyrecordchapter.css";

/**
 * One named row of the Record keeping chapter: icon, name, value. Not a `Panel`
 * in `Chapter rows`: that names a row in the card title's size and has no icon.
 */
export function RecordRow({
  icon,
  title,
  children,
}: Readonly<{ icon: ReactNode; title: string; children: ReactNode }>) {
  const titleId = useId();
  return (
    <section className="co-record-row" aria-labelledby={titleId}>
      <div className="co-record-head">
        <span className="co-record-icon" aria-hidden="true">
          {icon}
        </span>
        <Heading size="xsmall" as="h3" id={titleId} className="co-record-name">
          {title}
        </Heading>
      </div>
      <div className="co-record-value">{children}</div>
    </section>
  );
}

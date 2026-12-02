// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WriteToRecord } from "../lib/writeto";
import { ContactLink, CopyEmail, EmailFace } from "./contactlink";

/**
 * An address on a record's Reach row: it opens the composer filed under
 * `record`, and the glyph beside it copies it. `readOnly` keeps it as text.
 */
export function ReachEmail({
  address,
  record,
  readOnly,
}: Readonly<{
  address: string;
  record: WriteToRecord;
  readOnly?: boolean;
}>) {
  return (
    <span className="contactlink-copyable">
      <ContactLink
        kind="email"
        value={address}
        record={record}
        readOnly={readOnly}
      >
        <EmailFace address={address} />
      </ContactLink>
      <CopyEmail address={address} />
    </span>
  );
}

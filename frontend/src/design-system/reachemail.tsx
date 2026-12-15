// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WriteToRecord } from "../lib/writeto";
import { ContactLink, CopyEmail } from "./contactlink";

/**
 * An address on a record's Reach row: it opens the composer filed under
 * `record`, and the glyph beside it copies it. One line, cut with an ellipsis
 * where the column is narrow; the tip and the copy carry the whole address.
 * `readOnly` keeps it as text.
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
        <span title={address}>{address}</span>
      </ContactLink>
      <CopyEmail address={address} />
    </span>
  );
}

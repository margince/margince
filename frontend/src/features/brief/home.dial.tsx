// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { CallAction } from "../../design-system/callaction";
import { telUri } from "../../format/contacturi";
import { type CallRecord, CallStartProvider } from "../../lib/callstart";
import { HomeNumber } from "./home.number";

/**
 * The panel's call control. It dials with a `tel:` link and the number stands
 * beside it. The press tells the panel that a call began; it logs nothing and
 * opens no form, because the outcomes are under it. Without a number to dial
 * the row keeps `otherwise`, its way to the record.
 */
export function HomeDial({
  phone,
  label,
  record,
  onDial,
  otherwise,
}: Readonly<{
  phone: string | null | undefined;
  label: string | undefined;
  record: CallRecord | undefined;
  onDial: () => void;
  otherwise: ReactNode;
}>) {
  if (!phone || !label || !record || !telUri(phone)) return otherwise;
  return (
    <>
      <span className="home-main">
        <CallStartProvider start={onDial}>
          <CallAction
            appearance="button"
            filled
            record={record}
            number={phone}
            label={label}
          />
        </CallStartProvider>
      </span>
      <HomeNumber phone={phone} />
    </>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import {
  CounterpartyHoldRow,
  holdCoveringDomain,
  useCounterpartyHolds,
} from "../../components/counterparty-hold";
import { Disclosure } from "../../design-system/disclosure";
import { Lock } from "../../design-system/icons";
import { QueryGate } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { RecordRow } from "./companyrecordrow";
import { companyWebsite } from "./companywebsite";

type Company = components["schemas"]["Company"];

// Keeping a whole account's correspondence private, from the account page.
//
// The account's own domain is what a hold names here. An advisory firm answers
// from whichever address picked up the file, so the domain covers the whole
// relationship. Drawn only when the account has a domain. A hold has to name
// something, and `website_url` is derived from the primary domain row, so its
// absence means there is nothing to name.
export function CompanyHoldSection({
  company,
}: Readonly<{ company: Company | undefined }>) {
  const host = hostOf(company ? companyWebsite(company) : undefined);
  return host ? <HoldRow host={host} /> : null;
}

function HoldRow({ host }: Readonly<{ host: string }>) {
  const t = useT();
  const holds = useCounterpartyHolds();
  return (
    <RecordRow icon={<Lock />} title={t("hold.sectionTitle")}>
      <QueryGate
        query={holds}
        pendingLabel={t("hold.sectionTitle")}
        pendingLines={1}
      >
        {(held) => (
          <Disclosure
            className="co-record-disclosure"
            summary={t(
              holdCoveringDomain(held.data, host)
                ? "co.record.mailPrivate"
                : "co.record.mailDefault",
            )}
          >
            <div className="co-record-fold">
              <CounterpartyHoldRow scope={{ domain: host }} />
            </div>
          </Disclosure>
        )}
      </QueryGate>
    </RecordRow>
  );
}

// The registrable host inside a derived website URL, or nothing when the value
// is absent or not a URL this can read. Never throws: an account
// with an unparseable website offers no hold.
function hostOf(website: string | null | undefined): string | undefined {
  if (!website) {
    return undefined;
  }
  try {
    return new URL(website).hostname.replace(/^www\./, "").toLowerCase();
  } catch {
    return undefined;
  }
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n";
import { ZaloValuesChecked } from "./connectors.addchannel.business";
import {
  type BusinessAccount,
  businessAccountsKey,
  checkZaloSetup,
} from "./connectors.businessapi";
import { SetupCheckDialog } from "./connectors.setupcheck";

/** Checks a connected Official Account as the connect did: Zalo renews its
 *  tokens and the renewed pair opens the OA. A check renews the pair, and a
 *  refused one parks the account, so the row's list is read again after it. */
export function ZaloCheckDialog({
  account,
  onClose,
}: Readonly<{ account: BusinessAccount; onClose: () => void }>) {
  const t = useT();
  const qc = useQueryClient();
  return (
    <SetupCheckDialog
      name={account.name}
      checking={t("connectors.zalo.checking")}
      queryKey={["zalo-setup", account.id]}
      run={async () => {
        try {
          return await checkZaloSetup(account.id);
        } finally {
          void qc.invalidateQueries({
            queryKey: businessAccountsKey("zalo-oa"),
          });
        }
      }}
      facts={(setup) => (
        <ZaloValuesChecked officialAccount={setup.oaName ?? setup.oaId} />
      )}
      onClose={onClose}
    />
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { useT } from "../../i18n";
import {
  type BusinessAccount,
  businessAccountsKey,
  checkZaloSetup,
  type ZaloSetup,
} from "./connectors.businessapi";
import { SetupCheckDialog } from "./connectors.setupcheck";

/** Checks a connected Official Account as the connect did: Zalo renews its
 *  tokens and the pair opens the OA. A check renews the pair, and a refused
 *  one parks the account, so the row's list is read again after it. */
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
      facts={(setup) => <ZaloSetupChecked setup={setup} />}
      onClose={onClose}
    />
  );
}

/** What the check proved, worded for an account already connected: whether
 *  this check renewed the pair, and the OA the pair opens. */
function ZaloSetupChecked({ setup }: Readonly<{ setup: ZaloSetup }>) {
  const t = useT();
  return (
    <Checklist>
      <ChecklistStep
        state="done"
        title={t(
          setup.renewed
            ? "connectors.zalo.check.renewed"
            : "connectors.zalo.check.fresh",
        )}
        caption={t(
          setup.renewed
            ? "connectors.zalo.check.renewedHelp"
            : "connectors.zalo.check.freshHelp",
        )}
      />
      <ChecklistStep
        state="done"
        title={t("connectors.zalo.check.account", {
          name: setup.oaName ?? setup.oaId,
        })}
        caption={t("connectors.zalo.check.accountHelp")}
      />
    </Checklist>
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { SetupCheckDialog } from "../../components/setupcheck";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { useT } from "../../i18n";
import {
  type BusinessAccount,
  businessAccountsKey,
  checkZaloSetup,
  type ZaloSetup,
} from "./connectors.businessapi";

/** Checks an Official Account as the connect did. A check renews the pair,
 *  and a refused one parks the account, so the list is read again after it. */
export function useZaloCheck() {
  const qc = useQueryClient();
  return async (id: string) => {
    try {
      return await checkZaloSetup(id);
    } finally {
      void qc.invalidateQueries({ queryKey: businessAccountsKey("zalo-oa") });
    }
  };
}

/** Checks a connected Official Account as the connect did: Zalo renews its
 *  tokens and the pair opens the OA. */
export function ZaloCheckDialog({
  account,
  onClose,
}: Readonly<{ account: BusinessAccount; onClose: () => void }>) {
  const t = useT();
  const check = useZaloCheck();
  return (
    <SetupCheckDialog
      name={account.name}
      checking={t("connectors.zalo.checking")}
      queryKey={["zalo-setup", account.id]}
      run={() => check(account.id)}
      facts={(setup) => <ZaloSetupChecked setup={setup} />}
      onClose={onClose}
    />
  );
}

/** What the check proved, worded for an account already connected: whether
 *  this check renewed the pair, and the OA the pair opens. */
export function ZaloSetupChecked({ setup }: Readonly<{ setup: ZaloSetup }>) {
  const t = useT();
  return (
    <Checklist label={t("connectors.zalo.check.label")}>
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

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { Button, Modal } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { useT } from "../../i18n";

/** The dialog Check setup opens on a company account's row. Opening it runs
 *  the provider's check once; Check again runs it once more. */
export function SetupCheckDialog<Result>({
  name,
  checking,
  queryKey,
  run,
  facts,
  intro,
  note,
  onAgain,
  onClose,
}: Readonly<{
  name: string;
  /** Says which provider is being asked while the check runs. */
  checking: string;
  queryKey: readonly unknown[];
  run: () => Promise<Result>;
  /** What the provider confirmed. */
  facts: (result: Result) => ReactNode;
  /** What the check does, said before its answer. */
  intro?: ReactNode;
  note?: ReactNode;
  /** Also runs on Check again, for what the answer may have changed. */
  onAgain?: () => void;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  // A query, so opening the dialog runs the check once; nothing keeps an
  // answer for the next dialog. A check can spend a token, so only a press
  // runs it again.
  const check = useQuery({
    queryKey,
    queryFn: run,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t("connectors.check.title", { name })}
      </Heading>
      <div className="form-stack">
        {intro && <p>{intro}</p>}
        {check.isFetching && <p>{checking}</p>}
        {check.data !== undefined && !check.isError && facts(check.data)}
        <ErrorLine error={check.isError && check.error} />
        {note}
        <div>
          <Button
            pending={check.isFetching}
            busyLabel={checking}
            onClick={() => {
              void check.refetch();
              onAgain?.();
            }}
          >
            {t("connectors.check.again")}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

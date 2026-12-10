// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { isLiveRun } from "../../lib/backfill-run";

// The account's import verbs live here. The hook holds the dialog's open state.
// The menu items open it, one on the window pick and one on the file step.

type CaptureConnection = components["schemas"]["CaptureConnection"];

/** Whether the import dialog is open, and whether it starts on the file step. */
export function useImportDialog() {
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState(false);
  return {
    open,
    file,
    set: (next: boolean) => {
      setFile(false);
      setOpen(next);
    },
    openFile: () => {
      setFile(true);
      setOpen(true);
    },
  };
}

/** The menu items that import older mail. A run in progress offers neither. */
export function ImportMenuItems({
  mail,
  onImport,
  onImportFile,
}: Readonly<{
  mail: CaptureConnection | null;
  onImport: () => void;
  onImportFile: () => void;
}>) {
  const t = useT();
  if (!mail || isLiveRun(mail.backfill?.state)) return null;
  return (
    <>
      <Button action="importActivities" onClick={onImport}>
        {t("connectors.menu.importOlder")}
      </Button>
      {mail.provider === "graph" && (
        <Button action="importActivities" onClick={onImportFile}>
          {t("backfill.pstCta")}
        </Button>
      )}
    </>
  );
}

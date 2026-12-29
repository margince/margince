// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { Button } from "../../design-system/atoms";
import { describedByIds } from "../../design-system/describedby";
import { ErrorLine } from "../../design-system/errorline";
import { SettingRow } from "../../design-system/settingrow";
import type { Toast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { closingLine, useSignOff } from "../mail/composesignoff";
import {
  type EmailSignature,
  useSaveSignature,
  useSignature,
} from "./settingssignature";
import {
  SignatureDialog,
  type SignatureOpening,
} from "./settingssignaturedialog";

export function SignatureSettingRow({ toast }: Readonly<{ toast: Toast }>) {
  const t = useT();
  const valueId = useId();
  const [opened, setOpened] = useState<SignatureOpening | null>(null);
  const [openings, setOpenings] = useState(0);
  const [reading, setReading] = useState(false);
  const [refusal, setRefusal] = useState(0);
  const read = useSignature();
  const signature = read.data;
  const answer = useSignatureAnswer(signature);
  const save = useSaveSignature(() => {
    setOpened(null);
    toast.show(t("settings.saved"));
  });
  // A failed background refetch keeps the editor; a failed read for this edit does not.
  const editRefused = read.isError && read.errorUpdateCount === refusal;
  // Counted, not `isError`: a retry clears that, and Retry would vanish under the press.
  const failed =
    editRefused || (signature === undefined && read.errorUpdateCount > 0);
  const value = failed ? (
    <ErrorLine inline key={read.errorUpdateCount}>
      {t("settings.signatureLoadFailed")}
    </ErrorLine>
  ) : (
    answer
  );
  // Another tab or an agent may have saved since the page read the signature.
  const readAndOpen = async () => {
    const pressedFrom = document.activeElement;
    setReading(true);
    const fresh = await read.refetch();
    setReading(false);
    if (fresh.isError) {
      setRefusal(fresh.errorUpdateCount);
    } else if (fresh.data && !focusMoved(pressedFrom)) {
      save.reset();
      setOpenings(openings + 1);
      setOpened({ signature: fresh.data, nth: openings });
    }
  };

  return (
    <>
      <SettingRow
        label={t("settings.signature")}
        description={t("settings.signatureSub")}
        value={value && <span id={valueId}>{value}</span>}
        control={(row) => (
          // One button for both verbs, so a retry that works leaves focus on Edit.
          <Button
            id={row.id}
            variant="ghost"
            aria-describedby={describedByIds(
              row["aria-describedby"],
              value && valueId,
            )}
            onClick={() => void (signature ? readAndOpen() : read.refetch())}
            disabled={(!signature && !failed) || save.isPending}
            pending={reading || (failed && read.isFetching)}
          >
            {t(failed ? "common.retry" : "settings.signatureEdit")}
          </Button>
        )}
      />
      <SignatureDialog
        opened={opened}
        onClose={() => setOpened(null)}
        save={save}
      />
    </>
  );
}

// iOS Safari focuses no tapped button, so the body or no focus is no move.
function focusMoved(from: Element | null): boolean {
  const now = document.activeElement;
  return now !== null && now !== document.body && now !== from;
}

// In the order the server picks a sign-off: own HTML, the company template,
// own text, then the closing it writes itself.
function useSignatureAnswer(
  stored: EmailSignature | undefined,
): string | undefined {
  const t = useT();
  const { signOff, failed } = useSignOff("", "");
  if (!stored) return undefined;
  if (stored.html) return t("settings.signatureOwnHtml");
  if (stored.template_active) return t("settings.signatureFromTemplate");
  const firstLine = stored.body.trim().split("\n")[0]?.trim();
  if (firstLine) return firstLine;
  if (signOff?.kind === "closing") {
    return t("settings.signatureClosing", {
      closing: closingLine(signOff.text),
    });
  }
  return failed || signOff?.kind === "none"
    ? t("settings.signatureNone")
    : undefined;
}

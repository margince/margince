// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { findingsIn } from "./dialogcancel.census";

const dialog = (cancel: string) =>
  `import { Modal } from "./modal";\nexport const A = () => (<Modal>${cancel}</Modal>);\n`;

describe("a dialog's Cancel takes the dialog's own way out", () => {
  it("finds a Cancel button that calls the close it was given", () => {
    expect(
      findingsIn(
        "x.tsx",
        dialog('<Button onClick={onClose}>{t("create.cancel")}</Button>'),
      ),
    ).toHaveLength(1);
    expect(
      findingsIn(
        "x.tsx",
        dialog(
          '<Button disabled={busy} onClick={reviewing ? back : onClose}>{t("deals.cancel")}</Button>',
        ),
      ),
    ).toHaveLength(1);
  });

  it("leaves DialogCancel, a verb of its own and a file with no dialog", () => {
    expect(
      findingsIn(
        "x.tsx",
        dialog(
          '<DialogCancel onClose={onClose}>{t("create.cancel")}</DialogCancel>',
        ),
      ),
    ).toEqual([]);
    expect(
      findingsIn(
        "x.tsx",
        dialog(
          '<Button onClick={() => setStep(1)}>{t("create.cancel")}</Button>',
        ),
      ),
    ).toEqual([]);
    expect(
      findingsIn(
        "x.tsx",
        dialog('<Button onClick={onClose}>{t("x.save")}</Button>'),
      ),
    ).toEqual([]);
    expect(
      findingsIn(
        "x.tsx",
        'export const A = () => <Button onClick={onClose}>{t("create.cancel")}</Button>;\n',
      ),
    ).toEqual([]);
  });
});

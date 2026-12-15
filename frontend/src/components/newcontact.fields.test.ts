// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { translate } from "../i18n";
import { wireKeys } from "./create.refusals";
import { footFieldOf, newContactFields } from "./newcontact.fields";

const t = Object.assign(
  (key: Parameters<typeof translate>[1]) => translate("en", key),
  { locale: "en" as const },
);

describe("the foot of the contact create form", () => {
  it.each(["email", "phone"])(
    "is named by no field, so a %s refusal with no place stays unplaced",
    (box) => {
      const declared = newContactFields(t, true, []).flatMap(wireKeys);
      expect(declared.length).toBeGreaterThan(0);
      expect(declared).not.toContain(footFieldOf(box));
    },
  );
});

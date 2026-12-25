// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { directIconImports } from "./vite-icon-imports";

const ICONS = "/app/src/design-system/icons";
const NAMES = { Mail: "mail", Pencil: "edit" };
const read = (code: string, importer = "/app/src/features/mail/row.tsx") =>
  directIconImports(code, importer, ICONS, NAMES);

describe("an import from the icon index", () => {
  it("reaches the file of each icon it names, under the name it is used by", () => {
    expect(
      read('import { Mail, Pencil as Pen } from "../../design-system/icons";'),
    ).toBe(
      'import { icon as Mail } from "../../design-system/icons/glyphs/mail.gen"; ' +
        'import { icon as Pen } from "../../design-system/icons/glyphs/edit.gen";',
    );
  });

  it("leaves types and unknown names at the index, types with no import left behind", () => {
    const code =
      'import {\n  Mail,\n  type LineIcon,\n  Nope,\n} from "../../design-system/icons";\nconst a = 1;';
    const direct = read(code);
    expect(direct.split("\n")).toHaveLength(code.split("\n").length);
    expect(direct).toContain(
      'import type { LineIcon } from "../../design-system/icons"; ' +
        'import { Nope } from "../../design-system/icons";',
    );
    expect(direct.split("\n").at(-1)).toBe("const a = 1;");
  });

  it("does not touch another folder called icons", () => {
    const code = 'import { Mail } from "./icons";';
    expect(read(code)).toBe(code);
    expect(read(code, "/app/src/design-system/button.tsx")).toContain(
      "glyphs/mail.gen",
    );
  });
});

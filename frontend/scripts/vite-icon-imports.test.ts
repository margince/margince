// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createServer } from "vite";
import { describe, expect, it, vi } from "vitest";
import { directIconImports, iconImports } from "./vite-icon-imports";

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

  it("reads past the comments between the names", () => {
    const code =
      'import {\n  Mail, // the envelope, not a letter\n  /* the verb */ Pencil,\n} from "../../design-system/icons";\nconst a = 1;';
    const direct = read(code);
    expect(direct).toContain("import { icon as Mail }");
    expect(direct).toContain("import { icon as Pencil }");
    expect(direct).not.toMatch(/envelope|verb|design-system\/icons"/);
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

describe("a dev server", () => {
  it("starts over once names.json changes, and for no other file", async () => {
    const root = mkdtempSync(join(tmpdir(), "icon-imports-"));
    const icons = join(root, "src/design-system/icons");
    mkdirSync(icons, { recursive: true });
    writeFileSync(join(icons, "names.json"), JSON.stringify(NAMES));
    const server = await createServer({
      root,
      configFile: false,
      logLevel: "silent",
      server: { middlewareMode: true, ws: false },
      plugins: [iconImports(root)],
    });
    try {
      const restart = vi.spyOn(server, "restart").mockResolvedValue();
      server.watcher.emit("change", join(icons, "motion.css"));
      expect(restart).not.toHaveBeenCalled();
      server.watcher.emit("change", join(icons, "names.json"));
      expect(restart).toHaveBeenCalledOnce();
    } finally {
      await server.close();
      rmSync(root, { recursive: true, force: true });
    }
  });
});

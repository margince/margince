// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  mkdirSync,
  mkdtempSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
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
  it("points at the new files once names.json changes, and starts over for no other", async () => {
    const root = realpathSync(mkdtempSync(join(tmpdir(), "icon-imports-")));
    const icons = join(root, "src/design-system/icons");
    mkdirSync(join(icons, "glyphs"), { recursive: true });
    for (const id of ["mail", "post"])
      writeFileSync(
        join(icons, `glyphs/${id}.gen.ts`),
        "export const icon = 1;",
      );
    writeFileSync(
      join(root, "src/design-system/button.tsx"),
      'import { Mail } from "./icons";\nexport const a = Mail;\n',
    );
    writeFileSync(join(icons, "names.json"), JSON.stringify(NAMES));
    const server = await createServer({
      root,
      configFile: false,
      logLevel: "silent",
      // The case sends each change itself. A real watcher reports the write as
      // well, and its second restart refuses the request under test.
      server: { middlewareMode: true, ws: false, watch: null },
      optimizeDeps: { noDiscovery: true },
      plugins: [iconImports(root)],
    });
    try {
      const restart = vi.spyOn(server, "restart");
      const served = async () =>
        (await server.transformRequest("/src/design-system/button.tsx"))?.code;
      expect(await served()).toContain("glyphs/mail.gen");
      server.watcher.emit("change", join(icons, "motion.css"));
      expect(restart).not.toHaveBeenCalled();
      const names = join(icons, "names.json");
      writeFileSync(names, JSON.stringify({ ...NAMES, Mail: "post" }));
      server.watcher.emit("change", names);
      expect(restart).toHaveBeenCalledOnce();
      await restart.mock.results[0].value;
      expect(await served()).toContain("glyphs/post.gen");
    } finally {
      await server.close();
      rmSync(root, { recursive: true, force: true });
    }
  });
});

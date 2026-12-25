import type { ExtensionDescriptor } from "@composition/extensions";
import { describe, expect, it } from "vitest";
import { meFixture } from "../testing/mefixture";
import {
  declaresHomeReplacement,
  EXTENSION_HOME_SECTIONS,
  homeLayout,
  homeReplacement,
} from "./extensionhome";

function unit(
  name: string,
  home?: ExtensionDescriptor["home"],
): ExtensionDescriptor {
  return {
    name,
    title: "",
    summary: "",
    verbs: [],
    entries: [],
    panels: [],
    secretScope: "",
    home,
  };
}

const Quotes = () => null;
const Backlog = () => null;
const QuotesHome = () => null;
const COMPONENTS = {
  quotes: { Quotes, QuotesHome },
  tasks: { Backlog },
};
const READER = meFixture({
  allow: { ext_quotes_quote: ["read"], ext_tasks_task: ["read"] },
});
const NAMES = (slots: ReturnType<typeof homeLayout>) =>
  slots.map((slot) => (slot.kind === "core" ? slot.section : slot.key));

describe("Home's layout", () => {
  it("is the core's own order when no unit declares anything", () => {
    expect(NAMES(homeLayout(READER, COMPONENTS, [unit("plain")]))).toEqual([
      ...EXTENSION_HOME_SECTIONS,
    ]);
  });

  it("leaves out a section a unit hides", () => {
    const registry = [
      unit("quotes", {
        changes: [{ action: "hide", section: "leads", reason: "r" }],
      }),
    ];
    expect(NAMES(homeLayout(READER, COMPONENTS, registry))).not.toContain(
      "leads",
    );
  });

  it("moves a section after another, or to the top when it names none", () => {
    const registry = [
      unit("quotes", {
        changes: [
          {
            action: "move",
            section: "other_work",
            after: "meetings",
            reason: "r",
          },
          { action: "move", section: "pipeline", reason: "r" },
        ],
      }),
    ];
    expect(NAMES(homeLayout(READER, COMPONENTS, registry))).toEqual([
      "pipeline",
      "meetings",
      "other_work",
      "win",
      "work_queue",
      "leads",
    ]);
  });

  it("adds a unit's section after its anchor, in declaration order across units", () => {
    const add = (after: string, name: string, object: string) =>
      ({
        action: "add",
        after,
        export: name,
        object,
        reason: "r",
      }) as const;
    const registry = [
      unit("quotes", {
        changes: [add("work_queue", "Quotes", "ext_quotes_quote")],
      }),
      unit("tasks", {
        changes: [add("work_queue", "Backlog", "ext_tasks_task")],
      }),
    ];
    const names = NAMES(homeLayout(READER, COMPONENTS, registry));
    const at = names.indexOf("work_queue");
    expect(names.slice(at, at + 3)).toEqual([
      "work_queue",
      "quotes:Quotes",
      "tasks:Backlog",
    ]);
  });

  it("leaves out an added section the reader may not read", () => {
    const registry = [
      unit("quotes", {
        changes: [
          {
            action: "add",
            export: "Quotes",
            object: "ext_quotes_quote",
            reason: "r",
          },
        ],
      }),
    ];
    const refused = meFixture({ allow: {} });
    expect(NAMES(homeLayout(refused, COMPONENTS, registry))).toEqual([
      ...EXTENSION_HOME_SECTIONS,
    ]);
  });

  it("leaves out an added section whose component the unit does not export", () => {
    const registry = [
      unit("quotes", {
        changes: [
          {
            action: "add",
            export: "Missing",
            object: "ext_quotes_quote",
            reason: "r",
          },
        ],
      }),
    ];
    expect(NAMES(homeLayout(READER, COMPONENTS, registry))).toEqual([
      ...EXTENSION_HOME_SECTIONS,
    ]);
  });

  it("keeps a hidden section as a place to anchor an added one", () => {
    const registry = [
      unit("quotes", {
        changes: [
          { action: "hide", section: "win", reason: "r" },
          {
            action: "add",
            after: "win",
            export: "Quotes",
            object: "ext_quotes_quote",
            reason: "r",
          },
        ],
      }),
    ];
    expect(NAMES(homeLayout(READER, COMPONENTS, registry))).toEqual([
      "meetings",
      "quotes:Quotes",
      "work_queue",
      "pipeline",
      "leads",
      "other_work",
    ]);
  });
});

describe("a unit's replacement of Home", () => {
  const replacing = unit("quotes", {
    replace: { export: "QuotesHome", object: "ext_quotes_quote", reason: "r" },
  });

  it("is offered to a reader who may read its object", () => {
    expect(homeReplacement(READER, COMPONENTS, [replacing])?.unit).toBe(
      "quotes",
    );
  });

  it("falls back to the core's Home for a reader without the object", () => {
    const refused = meFixture({ allow: {} });
    expect(homeReplacement(refused, COMPONENTS, [replacing])).toBeNull();
  });

  it("falls back when the unit is off, which leaves it out of the registry", () => {
    expect(homeReplacement(READER, {}, [])).toBeNull();
    expect(declaresHomeReplacement([])).toBe(false);
  });

  it("falls back when no unit declares one, and when the export is missing", () => {
    expect(homeReplacement(READER, COMPONENTS, [unit("tasks")])).toBeNull();
    expect(homeReplacement(READER, { quotes: {} }, [replacing])).toBeNull();
    expect(declaresHomeReplacement([replacing])).toBe(true);
  });
});

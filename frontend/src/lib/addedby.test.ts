// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { type Translator, translate } from "../i18n";
import { type AddedByRecord, addedByReading } from "./addedby";

const t: Translator = (key, params) => translate("en", key, params);

const READER = "u-reader";
const LENA = "u-lena";

function read(record: AddedByRecord, memberName?: string) {
  return addedByReading(record, { viewerId: READER, memberName }, t);
}

// Each channel a record arrives by, in the words the Added by row shows.
describe("who added a record, and how", () => {
  it.each([
    [{ source: "manual", captured_by: `human:${READER}` }, "You, typed in"],
    [{ source: "import", captured_by: `human:${READER}` }, "You, by import"],
    [{ source: "webform", captured_by: "system:webform" }, "Web form"],
    [
      { source: "webform", web_form_name: "Contact us" },
      "Web form “Contact us”",
    ],
    [{ source: "api", captured_by: "agent:integration" }, "Integration"],
    [
      { source: "automation", captured_by: "system:lead_sla_scan" },
      "Automation",
    ],
    [
      { source: "capture", captured_by: "connector:gmail:u-1" },
      "Capture from Gmail",
    ],
    [{ source: "capture" }, "Conversation capture"],
    [{ source: "manual" }, "Created manually"],
    [{}, "Not recorded"],
  ] as const)("%o reads %s", (record, words) => {
    expect(read(record).value).toBe(words);
  });

  it("names a colleague by the directory's name, else as a colleague", () => {
    const typed = { source: "manual", captured_by: `human:${LENA}` };
    expect(read(typed, "Lena Fischer").value).toBe("Lena Fischer, typed in");
    expect(read(typed).value).toBe("A colleague, typed in");
    expect(read({ ...typed, source: "import" }).value).toBe(
      "A colleague, by import",
    );
  });

  // captured_by on an imported row names only the seat that ran the import, so
  // an import stamp or the wire's imported_from wins over "typed in".
  it("reads an import from its stamp or imported_from, with the upload behind it", () => {
    const stamped = read({
      source: "mirror:csv:pipedrive-export:contact:p-9",
      captured_by: `human:${READER}`,
    });
    expect(stamped).toEqual({
      value: "You, by import",
      details: ["From the import “pipedrive-export”"],
    });
    expect(
      read({ source: "manual", imported_from: "", captured_by: "system:x" })
        .value,
    ).toBe("Import");
  });

  it("names the author an import carried over, and the seat that ran it behind", () => {
    const reading = read({
      source: "import",
      captured_by: `human:${READER}`,
      author: { display_name: "Mutaz Suleiman", via: "hubspot" },
    });
    expect(reading).toEqual({
      value: "Mutaz Suleiman, in HubSpot",
      details: ["You imported it here"],
    });
  });

  it("names an agent and the colleague it worked for", () => {
    const agent = "agent:0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a69";
    expect(read({ source: "manual", captured_by: agent }).value).toBe(
      "An AI agent",
    );
    expect(
      read({
        source: "manual",
        captured_by: agent,
        created_by: {
          actor_type: "agent",
          actor_id: agent,
          agent_client: "Claude",
          on_behalf_of_name: "Anna Weber",
        },
      }).value,
    ).toBe("Claude, for Anna Weber");
  });

  it("keeps the raw channel word and an import's namespace off the page", () => {
    const shown = [
      read({ source: "manual", source_system: "hubspot" }),
      read({ source: "import", source_system: "mirror:csv:x:contact:1" }),
    ].flatMap((reading) => [reading.value, ...reading.details]);
    expect(shown).toEqual(["Created manually", "Via HubSpot", "Import"]);
  });

  it("opens an aside only when it has something the value leaves out", () => {
    expect(
      read({ source: "import", captured_by: "human:u-1" }).details,
    ).toEqual([]);
    expect(
      read({ source: "manual", created_from_activity_id: "a-1" }).details,
    ).toEqual(["Read from a record."]);
  });
});

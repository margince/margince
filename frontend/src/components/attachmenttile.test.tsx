/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider, translate } from "../i18n";
import { AttachmentTile, categoryCuts } from "./attachmenttile";

type Attachment = components["schemas"]["Attachment"];

function file(source: string): Attachment {
  return {
    id: "a-1",
    entity_type: "company",
    entity_id: "o-1",
    filename: "sow.pdf",
    category: "contract",
    source,
    captured_by: "human:u-1",
    created_at: "2026-08-01T09:00:00Z",
  };
}

afterEach(cleanup);

describe("the source a file arrived by, on a library tile", () => {
  it("names an upload in the reader's language, never the stored word", () => {
    render(
      <LocaleProvider initial="de">
        <AttachmentTile file={file("upload")} withSource />
      </LocaleProvider>,
    );
    expect(
      screen.getByText(translate("de", "docs.source.upload"), { exact: false }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/\bupload\b/)).toBeNull();
  });

  it("names nothing for a source this build has no label for", () => {
    render(
      <LocaleProvider initial="en">
        <AttachmentTile file={file("imap")} withSource />
      </LocaleProvider>,
    );
    expect(screen.queryByText(/imap/)).toBeNull();
  });
});

describe("the stage of a library tile", () => {
  const stage = (overrides: Partial<Attachment>) => {
    const { container } = render(
      <LocaleProvider initial="en">
        <AttachmentTile
          file={{
            ...file("zalo_oa"),
            filename: "Photo 2026-12-11 08-45-30.jpg",
            category: "message_attachment",
            content_type: "image/jpeg",
            ...overrides,
          }}
        />
      </LocaleProvider>,
    );
    return container.querySelector(".board-doc-stage");
  };

  it("shows a chat photo as the picture it is", () => {
    const picture = stage({})?.querySelector("img");
    expect(picture?.getAttribute("src")).toBe("/v1/attachments/a-1");
    expect(stage({})?.querySelector(".board-doc-page")).toBeNull();
  });

  it.each([
    ["a document", { content_type: "application/pdf" }],
    ["a file kept by name only", { bytes_withheld: true }],
    ["a picture by link", { url: "https://example.test/a.jpg" }],
    [
      "a vector image, which may carry script",
      { content_type: "image/svg+xml" },
    ],
  ])("draws a page for %s", (_, overrides: Partial<Attachment>) => {
    const drawn = stage(overrides);
    expect(drawn?.querySelector("img")).toBeNull();
    expect(drawn?.querySelector(".board-doc-page")).not.toBeNull();
  });
});

function cutFile(id: string, category: Attachment["category"]): Attachment {
  return {
    id,
    entity_type: "company",
    entity_id: "o-1",
    filename: `${id}.pdf`,
    category,
    source: "upload",
    captured_by: "human:u-1",
    created_at: "2026-08-01T09:00:00Z",
  };
}

describe("the category chips over a list of files", () => {
  it("adds a chip for each other category a file holds", () => {
    expect(
      categoryCuts(
        [cutFile("a", "contract"), cutFile("b", "offer")],
        ["offer"],
        "",
      ),
    ).toEqual(["offer", "contract"]);
  });

  // A chip that vanished while pressed would leave its filter on with no
  // control to take it off.
  it("keeps the pressed chip once no file holds its category", () => {
    expect(
      categoryCuts([cutFile("b", "offer")], ["offer"], "contract"),
    ).toEqual(["offer", "contract"]);
  });
});

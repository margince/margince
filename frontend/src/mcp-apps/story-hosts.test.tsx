// @vitest-environment happy-dom

import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { slippingFixture } from "./attention/fixture";
import { builtDocument, DocumentHost } from "./story-hosts";

const TITLE = "What needs attention";

afterEach(() => {
  vi.restoreAllMocks();
});

function host(html: string | undefined) {
  return render(
    <DocumentHost
      html={html}
      theme="light"
      answer={slippingFixture}
      title={TITLE}
    />,
  );
}

describe("the document story host", () => {
  it("logs an error and names the build command when the document is missing", () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    host(undefined);
    expect(screen.getByText("node scripts/build-mcp-apps.mjs")).toBeTruthy();
    expect(logged).toHaveBeenCalledWith(
      expect.stringMatching(/^What needs attention: .*build-mcp-apps\.mjs/),
    );
  });

  it("frames a built document without logging an error", () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    host("<!doctype html><title>built</title>");
    expect(screen.getByTitle(TITLE).tagName).toBe("IFRAME");
    expect(logged).not.toHaveBeenCalled();
  });
});

describe("builtDocument", () => {
  const glob = { "/dist/mcp-apps/attention.html": "<html></html>" };

  it("answers the document built for the view", () => {
    expect(builtDocument(glob, "attention")).toBe("<html></html>");
  });

  it("answers undefined for a view with no built document", () => {
    expect(builtDocument(glob, "forecast")).toBeUndefined();
  });
});

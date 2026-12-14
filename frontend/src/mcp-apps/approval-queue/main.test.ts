// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { expectReadable } from "../readable.testkit";
import { speak } from "../words.testkit";
import { approvalQueueFixture } from "./fixture";

const calls: { tool: string; args: Record<string, unknown> }[] = [];
const asked: string[] = [];
let proxies = true;

vi.mock("../actions", () => ({
  declareActions: vi.fn(),
  canCallTools: () => proxies,
  callServerTool: async (tool: string, args: Record<string, unknown>) => {
    calls.push({ tool, args });
    return { ok: true, data: {}, warnings: [] };
  },
  askAssistant: (text: string) => {
    asked.push(text);
  },
}));

const { render } = await import("./main");

function mount(data: unknown = approvalQueueFixture.data): HTMLElement {
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  render(root, data, []);
  return root;
}

const labels = (root: HTMLElement) =>
  [...root.querySelectorAll("button")].map((b) => b.textContent);

async function press(root: HTMLElement, label: string, nth = 0) {
  [...root.querySelectorAll("button")]
    .filter((b) => b.textContent === label)
    [nth]?.click();
  await new Promise((r) => setTimeout(r, 0));
}

const FIRST = "0195c3a0-0000-7000-8000-0000000000b1";
const BUNDLE = "0195c3a0-0000-7000-8000-0000000000c1";

afterEach(() => {
  vi.restoreAllMocks();
});

beforeEach(() => {
  calls.length = 0;
  asked.length = 0;
  proxies = true;
});

describe("the approval queue", () => {
  it("lists every proposal with its own answers, and counts what waits", () => {
    const root = mount();
    expectReadable(root);
    expect(root.querySelectorAll(".dcard")).toHaveLength(3);
    expect(root.querySelector(".panel-head")?.textContent).toContain("3");
    expect(labels(root).filter((l) => l === "Approve")).toHaveLength(3);
  });

  it("shows the heading and a zero count, and no body, for an empty page", () => {
    const root = mount({ approvals: [] });
    expect(root.querySelector("h1")?.textContent).toBe("Pending approvals");
    expect(root.querySelector(".panel-head")?.textContent).toContain("0");
    expect(root.querySelector(".panel-body")).toBeNull();
    expect(labels(root)).toEqual([]);
  });

  it("answers one proposal by its id and hands the go-ahead back", async () => {
    const root = mount();
    await press(root, "Approve");
    expect(calls).toEqual([
      {
        tool: "decide_approvals",
        args: { staged_action_id: FIRST, decision: "approve" },
      },
    ]);
    expect(asked[0]).toContain(`approval_id ${FIRST}`);
    expect(labels(root).filter((l) => l === "Approve")).toHaveLength(2);
    expect(root.querySelector(".view-hero-figure")?.textContent).toBe(
      "2decisions waiting",
    );
  });

  it("answers a bundle's waiting members together", async () => {
    const root = mount();
    await press(root, "Approve all 2");
    expect(calls).toEqual([
      {
        tool: "decide_approvals",
        args: { bundle_id: BUNDLE, decision: "approve" },
      },
    ]);
    expect(root.querySelectorAll(".dcard .settled")).toHaveLength(2);
    expect(labels(root)).not.toContain("Approve all 2");
  });

  it("offers no bundle answer while members may sit on a later page", () => {
    const root = mount({
      ...(approvalQueueFixture.data as object),
      next_cursor: "page-2",
    });
    expect(labels(root)).not.toContain("Approve all 2");
  });

  it("leaves a member answered on its own out of the bundle answer", async () => {
    const root = mount();
    await press(root, "Reject", 1);
    expect(labels(root)).not.toContain("Approve all 2");
  });

  it("offers no bundle answer when the host will not run tools", () => {
    proxies = false;
    const root = mount();
    expect(labels(root)).not.toContain("Approve all 2");
    expect(
      labels(root).filter((l) => l === "Ask the assistant to decide"),
    ).toHaveLength(3);
  });

  it("asks the assistant for the next page when there is one", async () => {
    const root = mount({
      ...(approvalQueueFixture.data as object),
      next_cursor: "page-2",
    });
    await press(root, "Next page");
    expect(calls).toEqual([]);
    expect(asked[0]).toContain("page-2");
  });

  it("offers no answer on a proposal already answered", () => {
    const root = mount({
      approvals: [
        {
          staged_action_id: FIRST,
          kind: "advance_deal",
          status: "rejected",
          summary: "Move Acme renewal to Negotiation",
          proposed_by: "agent:claude",
        },
      ],
    });
    expect(labels(root)).toEqual([]);
    expect(root.querySelector(".dcard-meta")?.textContent).toContain(
      "Rejected",
    );
  });

  it("says the queue could not be read when the call was refused", () => {
    const root = document.createElement("main");
    render(root, null, [], { refusal: "The read scope is missing." });
    expect(root.querySelector("h1")?.textContent).toBe(
      "Could not load approvals.",
    );
  });
});

describe("the approval queue in the host's language", () => {
  it("draws German for a regional German host and sets the document language", () => {
    speak("de-AT", "en");
    const root = mount();
    expect(root.querySelector("h1")?.textContent).toBe("Offene Freigaben");
    expect(labels(root).filter((l) => l === "Freigeben")).toHaveLength(3);
    expect(document.documentElement.lang).toBe("de");
  });

  it("draws Vietnamese, and English for a language it does not ship", () => {
    speak("vi-VN");
    expect(mount().querySelector("h1")?.textContent).toBe("Yêu cầu chờ duyệt");
    expect(document.documentElement.lang).toBe("vi");
    speak("fr-FR");
    expect(mount().querySelector("h1")?.textContent).toBe("Pending approvals");
    expect(document.documentElement.lang).toBe("en");
  });

  it("keeps the next-page request and its cursor in English", async () => {
    speak("de");
    const root = mount({
      ...(approvalQueueFixture.data as object),
      next_cursor: "page-2",
    });
    await press(root, "Nächste Seite");
    expect(asked).toEqual([
      "Show me the next page of approvals waiting for me (cursor page-2).",
    ]);
  });

  it("keeps the refusal in the host's language", () => {
    speak("de");
    const root = document.createElement("main");
    render(root, null, [], { refusal: "The read scope is missing." });
    expect(root.querySelector("h1")?.textContent).toBe(
      "Freigaben konnten nicht geladen werden.",
    );
  });

  it("drops the lead sentence on a fully answered page that has another page", () => {
    const root = mount({
      approvals: [
        {
          staged_action_id: FIRST,
          kind: "advance_deal",
          status: "approved",
          summary: "Move Acme renewal to Negotiation",
          proposed_by: "agent:claude",
        },
      ],
      next_cursor: "page-2",
    });
    expect(root.querySelector(".view-hero-sentence")).toBeNull();
    expect(root.querySelector(".view-hero-number")?.textContent).toBe("0");
    expect(labels(root)).toEqual(["Next page"]);
    expect(root.textContent).not.toContain("More are waiting");
  });

  it("offers no next page on the last page", () => {
    expect(labels(mount())).not.toContain("Next page");
  });
});

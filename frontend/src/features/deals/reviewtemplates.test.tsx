/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as renderIn,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import type { ReviewTemplate } from "./outcomereview.queries";
import { ReviewTemplatesCard } from "./reviewtemplates";

// What a closed deal is asked, one panel per template, so an administrator
// reads the questions under the template that asks them.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

function template(over: Partial<ReviewTemplate>): ReviewTemplate {
  return {
    id: "11111111-1111-4111-8111-111111111111",
    key: "win_review",
    label: "Win review",
    outcome: "won",
    questions: [
      { key: "why", label: "Why did we win?", type: "text", required: true },
      {
        key: "else",
        label: "Who else were they considering?",
        type: "text",
        required: false,
      },
    ],
    version: 1,
    active: true,
    system: true,
    created_at: "2026-09-01T10:00:00Z",
    updated_at: "2026-09-01T10:00:00Z",
    ...over,
  };
}

const TEMPLATES = [
  template({}),
  template({
    id: "22222222-2222-4222-8222-222222222222",
    key: "loss_review",
    label: "Loss review",
    outcome: "lost",
    questions: [
      {
        key: "why_lost",
        label: "What decided it against us?",
        type: "text",
        required: false,
      },
    ],
  }),
];

function served(
  allow: GrantSpec,
  onPatch = vi.fn(),
  templates: readonly ReviewTemplate[] = TEMPLATES,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input instanceof Request ? input.url : input);
      const method =
        input instanceof Request ? input.method : (init?.method ?? "GET");
      if (method === "PATCH") {
        const body = input instanceof Request ? await input.json() : init?.body;
        onPatch(url, body);
        return jsonResponse(TEMPLATES[0]);
      }
      if (url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({ roles: ["admin"], allow }));
      }
      if (url.includes("/activity-review-templates")) {
        return jsonResponse({ data: templates });
      }
      return jsonResponse({ data: [], page: {} });
    }),
  );
}

const EDITOR: GrantSpec = { custom_field: ["read", "update"] };

describe("outcome review questions", () => {
  it("words a shipped template and its built-in questions in the reader's language, a reworded one as written", async () => {
    served({ custom_field: ["read"] }, vi.fn(), [
      template({
        label_key: "reviewTemplates.builtin.win_review",
        questions: [
          {
            key: "why_we_won",
            label: "Why did we win?",
            label_key: "reviewTemplates.builtin.question.why_we_won",
            type: "text",
            required: true,
          },
          {
            key: "pricing",
            label: "Giá có phải lý do?",
            type: "text",
            required: false,
          },
        ],
      }),
    ]);
    renderIn(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="vi">
          <ReviewTemplatesCard />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(
      await screen.findByText(
        translate("vi", "reviewTemplates.builtin.win_review"),
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(
        translate("vi", "reviewTemplates.builtin.question.why_we_won"),
      ),
    ).toBeTruthy();
    expect(screen.getByText("Giá có phải lý do?")).toBeTruthy();
  });

  it("lists each template's questions in order under that template's own heading", async () => {
    served(EDITOR);
    render(<ReviewTemplatesCard />);

    const win = await screen.findByRole("list", { name: "Win review" });
    expect(
      within(win)
        .getAllByRole("listitem")
        .map(
          (item) => item.querySelector(".reviewtemplate-label")?.textContent,
        ),
    ).toEqual(["Why did we win?", "Who else were they considering?"]);
    const loss = screen.getByRole("list", { name: "Loss review" });
    expect(win.tagName).toBe("OL");
    expect(within(loss).getAllByRole("listitem")).toHaveLength(1);
  });

  it("marks only the questions that must be answered", async () => {
    served(EDITOR);
    render(<ReviewTemplatesCard />);

    const win = await screen.findByRole("list", { name: "Win review" });
    const [required, optional] = within(win).getAllByRole("listitem");
    expect(within(required).getByText("Required")).toBeTruthy();
    expect(within(optional).queryByText("Required")).toBeNull();
    expect(
      within(screen.getByRole("list", { name: "Loss review" })).queryByText(
        "Required",
      ),
    ).toBeNull();
  });

  it("puts each template's edit verb in its own head and opens that template", async () => {
    served(EDITOR);
    const user = userEvent.setup();
    render(<ReviewTemplatesCard />);

    const lossHead = await screen.findByRole("heading", {
      name: "Loss review",
    });
    const head = lossHead.closest<HTMLElement>(".panel-head");
    if (!head) throw new Error("the template name is not a panel title");
    const edit = screen.getByRole("button", {
      name: englishCopy["reviewTemplates.edit"],
      description: "Loss review",
    });
    expect(head.contains(edit)).toBe(true);
    await user.click(edit);

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", { name: "Loss review" }),
    ).toBeTruthy();
  });

  it("names each panel by its template and leaves the outcome to the name", async () => {
    served(EDITOR);
    render(<ReviewTemplatesCard />);

    expect(
      await screen.findByRole("region", { name: "Win review" }),
    ).toBeTruthy();
    expect(screen.getByRole("region", { name: "Loss review" })).toBeTruthy();
    expect(screen.queryByText("Won")).toBeNull();
    expect(screen.queryByText("Lost")).toBeNull();
  });

  it("offers no edit verb to a reader who may only read the questions", async () => {
    served({ custom_field: ["read"] });
    render(<ReviewTemplatesCard />);

    await screen.findByRole("list", { name: "Win review" });
    expect(
      screen.queryByRole("button", {
        name: englishCopy["reviewTemplates.edit"],
      }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["reviewTemplates.add"],
      }),
    ).toBeNull();
    expect(
      screen
        .getByRole("switch", { name: "Ask Win review when a deal closes" })
        .hasAttribute("disabled"),
    ).toBe(true);
  });

  it("retires a template with its switch, sending the version it read", async () => {
    const onPatch = vi.fn();
    served(EDITOR, onPatch);
    const user = userEvent.setup();
    render(<ReviewTemplatesCard />);

    await user.click(
      await screen.findByRole("switch", {
        name: "Ask Loss review when a deal closes",
      }),
    );
    await vi.waitFor(() => expect(onPatch).toHaveBeenCalled());
    expect(onPatch).toHaveBeenCalledWith(
      expect.stringContaining(
        "/activity-review-templates/22222222-2222-4222-8222-222222222222",
      ),
      { version: 1, active: false },
    );
  });

  it("opens a blank template from Add template for a seat that may create one", async () => {
    served({ custom_field: ["read", "create", "update"] });
    const user = userEvent.setup();
    render(<ReviewTemplatesCard />);

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["reviewTemplates.add"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", {
        name: englishCopy["reviewTemplates.newTitle"],
      }),
    ).toBeTruthy();
  });
});

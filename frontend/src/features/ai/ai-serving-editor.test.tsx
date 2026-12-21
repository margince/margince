// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { summarize } from "./ai-request-summary";
import { jsonResponse, render } from "./ai-routing.testkit";
import type { SliceValue } from "./ai-routing-slice";
import { ServingSection, servingBlocked } from "./ai-serving-editor";
import { RequestSummary } from "./ai-serving-reference";

// The serving editor in the binding dialog: when it applies, what the server's
// preview says about the text, and the request it shows for the tier.

type Routing = components["schemas"]["AiRouting"];

const ROUTING: Routing = {
  profile: "cloud_frontier",
  tiers: {
    cheap_cloud: {
      provider: "openai_compatible",
      model: "openai/gpt-oss-120b",
      base_url: "https://openrouter.ai/api",
    },
  },
  embeddings: {
    provider: "openai_compatible",
    model: "mistralai/mistral-embed-2312",
  },
  providers: {
    openai_compatible: {
      base_url: "https://openrouter.ai/api",
      upstream: { zdr: true },
    },
  },
};

const TIER: SliceValue = {
  kind: "tier",
  tier: "cheap_cloud",
  binding: ROUTING.tiers.cheap_cloud,
};

const SCHEMA = {
  openRouterProvider: {
    properties: {
      sort: {
        description: "Order candidate hosts.",
        "x-doc-url": "https://openrouter.ai/docs",
        "x-placement": "tier",
        oneOf: [],
      },
      zdr: {
        description: "Zero data retention.",
        type: "boolean",
        "x-placement": "connection",
      },
    },
  },
  openRouterReasoning: {
    properties: {
      effort: { enum: ["low", "high"], description: "The budget." },
    },
  },
};

function previewServer(answer: (body: Routing) => unknown) {
  const sent: Routing[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me"))
        return jsonResponse(
          meFixture({ allow: { ai_routing: ["read", "update"] } }),
        );
      if (req.url.includes("/ai/routing/schema")) return jsonResponse(SCHEMA);
      if (req.url.includes("/ai/routing/preview")) {
        const body: Routing = await req.json();
        sent.push(body);
        return jsonResponse(answer(body));
      }
      throw new Error(`unexpected request: ${req.method} ${req.url}`);
    }),
  );
  return sent;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function type(text: string) {
  fireEvent.change(
    screen.getByRole("textbox", { name: englishCopy["aiServing.json"] }),
    {
      target: { value: text },
    },
  );
}

describe("servingBlocked", () => {
  it("names why a lane takes no serving block", () => {
    expect(servingBlocked(TIER, ROUTING)).toBeNull();
    expect(
      servingBlocked(
        { kind: "decisions", tier: "default", binding: undefined },
        ROUTING,
      ),
    ).toBe("decisions");
    expect(
      servingBlocked(
        {
          kind: "decisions",
          tier: "default",
          binding: { provider: "gemini_decision", model: "gemini-decision-1" },
        },
        ROUTING,
      ),
    ).toBe("decisionsDirect");
    expect(
      servingBlocked(
        { ...TIER, binding: { provider: "gemini", model: "m" } },
        ROUTING,
      ),
    ).toBe("provider");
    const direct = {
      ...ROUTING,
      providers: { openai_compatible: { base_url: "https://api.mistral.ai" } },
    };
    expect(
      servingBlocked(
        { ...TIER, binding: { provider: "openai_compatible", model: "m" } },
        direct,
      ),
    ).toBe("host");
  });
});

describe("ServingSection", () => {
  it("says why a direct vendor gets no editor", () => {
    previewServer(() => ({}));
    render(
      <ServingSection
        value={{ ...TIER, binding: { provider: "gemini", model: "m" } }}
        routing={ROUTING}
        disabled={false}
        onChange={() => {}}
        onValid={() => {}}
        previewDelayMs={0}
      />,
    );
    expect(
      screen.queryByRole("textbox", { name: englishCopy["aiServing.json"] }),
    ).toBeNull();
    expect(
      screen.getByText(/Google Gemini serves this model itself/),
    ).toBeTruthy();
  });

  it("lists each problem the server names, on its line, and holds the save", async () => {
    previewServer(() => ({
      current_version: "v1",
      features: [],
      unused_tiers: [],
      errors: [
        {
          field: "tiers.cheap_cloud.routing.provider.sort.by",
          code: "setting_invalid",
          message: "must be one of price, throughput, latency.",
        },
        {
          field: "tiers.premium.routing.provider",
          code: "setting_invalid",
          message: "another lane's problem",
        },
      ],
    }));
    const onValid = vi.fn();
    render(
      <ServingSection
        value={TIER}
        routing={ROUTING}
        disabled={false}
        onChange={() => {}}
        onValid={onValid}
      />,
    );

    type(`{\n  "provider": {\n    "sort": { "by": "fastest" }\n  }\n}`);

    expect(await screen.findByText("1 problem")).toBeTruthy();
    expect(screen.getByText("provider.sort.by")).toBeTruthy();
    expect(screen.getByText("L3")).toBeTruthy();
    expect(screen.queryByText("another lane's problem")).toBeNull();
    expect(onValid).toHaveBeenLastCalledWith(false);
  });

  it("refuses text that does not parse without asking the server", async () => {
    const sent = previewServer(() => ({}));
    render(
      <ServingSection
        value={TIER}
        routing={ROUTING}
        disabled={false}
        onChange={() => {}}
        onValid={() => {}}
        previewDelayMs={0}
      />,
    );

    type(`{ "provider": `);

    expect(await screen.findByText("1 problem")).toBeTruthy();
    expect(
      sent.every((body) => body.tiers.cheap_cloud.routing === undefined),
    ).toBe(true);
  });

  it("shows the request the server merged, each key with where it came from", async () => {
    const sent = previewServer(() => ({
      current_version: "v1",
      features: [],
      unused_tiers: [],
      effective: {
        tiers: { cheap_cloud: { provider: { sort: "latency", zdr: true } } },
      },
    }));
    const onChange = vi.fn();
    const onValid = vi.fn();
    render(
      <ServingSection
        value={TIER}
        routing={ROUTING}
        disabled={false}
        onChange={onChange}
        onValid={onValid}
        previewDelayMs={0}
      />,
    );

    type(`{"provider":{"sort":"latency"}}`);

    expect(await screen.findByText("Pick the host by latency.")).toBeTruthy();
    expect(screen.getByText(englishCopy["aiServing.say.zdr"])).toBeTruthy();
    expect(screen.getByText(englishCopy["aiServing.source.tier"])).toBeTruthy();
    expect(screen.getByText("Connection")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["aiServing.say.taskEffort"]),
    ).toBeTruthy();
    expect(onChange).toHaveBeenLastCalledWith({
      provider: { sort: "latency" },
    });
    await waitFor(() => expect(onValid).toHaveBeenLastCalledWith(true));
    expect(sent.at(-1)?.tiers.cheap_cloud.routing).toEqual({
      provider: { sort: "latency" },
    });
    expect(
      await screen.findByText(englishCopy["aiServing.connectionOnly"]),
    ).toBeTruthy();
  });

  it("empties to the shipped default", async () => {
    previewServer(() => ({
      current_version: "v1",
      features: [],
      unused_tiers: [],
    }));
    const onChange = vi.fn();
    render(
      <ServingSection
        value={{
          ...TIER,
          binding: {
            ...TIER.binding,
            routing: { provider: { sort: "price" } },
          },
        }}
        routing={ROUTING}
        disabled={false}
        onChange={onChange}
        onValid={() => {}}
        previewDelayMs={0}
      />,
    );
    fireEvent.click(
      screen.getByRole("button", { name: englishCopy["aiServing.useDefault"] }),
    );
    expect(onChange).toHaveBeenLastCalledWith(undefined);
    expect(
      await screen.findByText(englishCopy["aiServing.shippedDefault"]),
    ).toBeTruthy();
  });
});

describe("ServingSection when the check fails", () => {
  it("never reads as valid when the server cannot check the value", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.endsWith("/v1/me"))
          return jsonResponse(
            meFixture({ allow: { ai_routing: ["read", "update"] } }),
          );
        if (req.url.includes("/ai/routing/schema")) return jsonResponse(SCHEMA);
        return jsonResponse(
          { title: "Unavailable", status: 503, code: "service_unavailable" },
          503,
        );
      }),
    );
    const onValid = vi.fn();
    render(
      <ServingSection
        value={TIER}
        routing={ROUTING}
        disabled={false}
        onChange={() => {}}
        onValid={onValid}
        previewDelayMs={0}
      />,
    );

    type(`{"provider":{"sort":"latency"}}`);

    expect(
      await screen.findByText(/The server could not check this value/),
    ).toBeTruthy();
    expect(screen.queryByText("Valid")).toBeNull();
    expect(onValid).not.toHaveBeenCalledWith(true);
  });

  it("asks nothing for a reader who may not save", () => {
    const sent = previewServer(() => ({}));
    render(
      <ServingSection
        value={TIER}
        routing={ROUTING}
        disabled
        onChange={() => {}}
        onValid={() => {}}
        previewDelayMs={0}
      />,
    );
    expect(sent).toEqual([]);
  });
});

describe("summarize", () => {
  it("credits the connection with its keys whatever the tier wrote", () => {
    const lines = summarize(
      {
        provider: { zdr: true, sort: { by: "price", partition: "none" } },
        reasoning: { effort: "low" },
      },
      {
        provider: { sort: { by: "price", partition: "none" } },
        reasoning: { effort: "low" },
      },
      true,
    );
    expect(lines.map((l) => [l.key, l.source])).toEqual([
      ["provider.zdr", "connection"],
      ["provider.sort", "tier"],
      ["reasoning.effort", "tier"],
    ]);
    expect(lines[1].sentence.key).toBe("aiServing.say.sortAcross");
  });

  it("says a privacy rule turned off is off, not on", () => {
    const lines = summarize(
      { provider: { zdr: false, enforce_distillable_text: false } },
      undefined,
      false,
    );
    expect(lines.map((l) => l.sentence.key)).toEqual([
      "aiServing.say.zdrOff",
      "aiServing.say.distillOff",
    ]);
  });

  it("calls a key the tier did not write the shipped default, and says the task decides an unset effort", () => {
    const lines = summarize(
      { provider: { quantizations: ["fp16"], max_price: { prompt: 1 } } },
      undefined,
      true,
    );
    expect(lines.map((l) => l.source)).toEqual(["default", "default", "task"]);
    expect(lines[1].sentence.params).toEqual({ prices: "prompt $1/1M" });
  });
});

describe("RequestSummary", () => {
  it("says OpenRouter picks the host when nothing beyond the task's level is sent", () => {
    previewServer(() => ({}));
    render(
      <RequestSummary
        lane="cheap_cloud"
        effective={{}}
        written={{}}
        pending={false}
      />,
    );
    expect(screen.getByText(englishCopy["aiServing.brokerOwn"])).toBeTruthy();
    expect(
      screen.getByText(englishCopy["aiServing.say.taskEffort"]),
    ).toBeTruthy();
    expect(screen.getByText(/every call from Everyday cloud,/)).toBeTruthy();
    expect(screen.queryByText(/cheap_cloud/)).toBeNull();
  });
});

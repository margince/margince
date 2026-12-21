// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// The model-binding shape, carried under $defs and served to the admin screen.
//
// Held as literals: the descriptions are hand-tuned and the key order is
// chosen. The tier enum comes from the task contract through ai.AllTiers, and
// the provider enums from the provider registry through ai.KnownProviders and
// ai.DecisionProviders.
const routingDefsTemplate = `{
  "aiRouting": {
    "description": "The tier-to-model binding a fresh installation is bootstrapped with. Consumed ONCE, at bootstrap: a running installation is rebound through Settings -> AI, and editing this afterwards changes nothing until the database is rebuilt.",
"type": "object",
"additionalProperties": false,
"required": ["profile", "tiers", "embeddings"],
"properties": {
  "profile": {
    "description": "Location ladder: eu_hosted (partner EU inference), sovereign (zero egress — cloud providers refused), cloud_frontier (BYOK cloud).",
    "enum": ["eu_hosted", "sovereign", "cloud_frontier"]
  },
  "tiers": {
    "description": "Capability tiers; bind each to one provider. An unbound tier is legal — the router degrades honestly.",
    "type": "object",
    "minProperties": 1,
    "additionalProperties": false,
    "propertyNames": { "enum": [__TIERS__] },
    "patternProperties": { ".*": { "$ref": "#/$defs/binding" } }
  },
  "embeddings": {
    "description": "The embedding lane, bound separately from chat (retrieval must survive a chat-budget exhaustion). Required.",
    "$ref": "#/$defs/embeddingsBinding"
  },
  "decisions": {
    "description": "The Default decision model. Optional: absent, every task on the Default decision tier goes to its own ladder. Present, a task on that tier is asked it first, with or without a certification record, and falls back to its ladder whenever the answer does not stand.",
    "$ref": "#/$defs/decisionsBinding"
  },
  "premium_decisions": {
    "description": "The Premium decision model. Optional: absent, a task on the Premium decision tier goes to its ladder. Each decision model answers only the tasks on its own tier.",
    "$ref": "#/$defs/decisionsBinding"
  },
  "task_decisions": {
    "description": "A task to the decision tier that answers it: default (the decisions lane) or premium (premium_decisions). Only a task that declares a decision form may be named. A task left out keeps the tier its contract declares.",
    "type": "object",
    "propertyNames": { "enum": [__DECISION_TASKS__] },
    "additionalProperties": { "enum": ["default", "premium"] }
  },
  "mail_review": {
    "description": "The model that writes mail assessment's review after its decision model scores a message. Both read the same private message, so both must answer at one host. Absent, mail assessment does not run.",
    "type": "object",
    "additionalProperties": false,
    "required": ["provider", "model"],
    "properties": {
      "provider": { "$ref": "#/$defs/binding/properties/provider" },
      "model":    { "type": "string", "minLength": 1, "description": "Provider-native model id." },
      "base_url": { "$ref": "#/$defs/binding/properties/base_url" }
    }
  },
  "task_ladders": {
    "description": "A task to the rungs walked under this binding, in order. Name at least one of the task's own rungs, without repeats. A task left out keeps its contract ladder.",
    "type": "object",
    "additionalProperties": {"type": "array", "minItems": 1, "uniqueItems": true, "items": {"enum": [__TIERS__]}}
  },
  "providers": {
    "description": "Provider name to what that provider is configured with, independent of any lane: its host and the broker's upstream pins. Every lane binding a provider reads them from here, so a host is written once. A lane's own base_url or pins (the older spelling) are lifted here when the provider names none.",
    "type": "object",
    "propertyNames": { "enum": [__PROVIDERS__] },
    "properties": {
      "gemini_vertex": { "$ref": "#/$defs/providerSettingsVertex" },
      "azure_openai": { "$ref": "#/$defs/providerSettingsAzure" }
    },
    "additionalProperties": { "$ref": "#/$defs/providerSettings" }
  }
}
  },

  "providerSettings": {
    "description": "One provider's configuration. An entry no lane binds is held to its shape only.",
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "base_url": { "type": "string", "description": "Where the provider is reached. REQUIRED on openai_compatible while a lane binds it (the vendor host root, NO /v1), on azure_openai while a lane binds it (the resource endpoint, https://<resource>.openai.azure.com), and on jev_compatible while the decisions lane binds it (the FULL decision endpoint, posted to as written). Empty ⇒ the adapter's compiled default." },
      "upstream": { "description": "openai_compatible on an OpenRouter host only: which upstream hosts may read this provider's requests, and under what privacy — only, ignore, allow_fallbacks, zdr, data_collection, enforce_distillable_text. Every lane on the provider is served under them; how each tier is served (sort, quantizations, latency) stays on its own routing.", "$ref": "#/$defs/connectionUpstream" }
    }
  },
  "providerSettingsVertex": {
    "description": "A gemini_vertex provider's configuration: its location is a Vertex AI location, and its host follows from it.",
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "base_url": { "$ref": "#/$defs/providerSettings/properties/base_url" },
      "upstream": { "$ref": "#/$defs/providerSettings/properties/upstream" },
      "location": { "type": "string", "pattern": "^(global|us|eu|[a-z]+-[a-z]+[0-9]{1,2})$", "description": "REQUIRED while a lane binds gemini_vertex: the Vertex AI location that serves the call and processes the prompt — eu, us, global, or a region such as europe-west4." }
    }
  },
  "providerSettingsAzure": {
    "description": "An azure_openai provider's configuration: its location is an Azure region, which the parser also checks against the regions this build knows.",
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "base_url": { "$ref": "#/$defs/providerSettings/properties/base_url" },
      "upstream": { "$ref": "#/$defs/providerSettings/properties/upstream" },
      "location": { "type": "string", "pattern": "^[A-Za-z][A-Za-z0-9]{2,30}$", "description": "REQUIRED while a lane binds azure_openai: the Azure region of the resource (such as swedencentral). A region this build does not know is blocked." }
    }
  },

  "binding": {
    "type": "object",
    "additionalProperties": false,
    "required": ["provider"],
    "properties": {
      "provider": {
        "description": "fake | anthropic | ollama | vllm | openai_compatible | openai | gemini | gemini_vertex | azure_openai. The only place vendor names appear.",
        "enum": ["fake", "anthropic", "ollama", "vllm", "openai_compatible", "openai", "gemini", "gemini_vertex", "azure_openai"]
      },
      "model":    { "type": "string", "description": "Provider-native model id. ollama/vllm default to a Gemma-class model when omitted (A23)." },
      "base_url": { "type": "string", "description": "Deprecated here: set the host on providers.<name>.base_url. Still accepted, and lifted onto the provider when it names none." },
      "location": { "type": "string", "description": "Deprecated here: set the location on providers.gemini_vertex.location or providers.azure_openai.location. Still accepted, and lifted onto the provider when it names none." },
      "input": {
        "description": "What the bound model can be GIVEN. On openai_compatible/vllm it is the whole answer (the carriage depends on which model was bound). On every other provider it NARROWS the carriage fixed in that adapter's wire — at most what the wire carries, at most what is declared — so it can take image away from a gemini tier and can never add a lane a wire lacks. Omit to take whatever the provider carries; write [text] to send it no attachments. Must include text.",
        "type": "array",
        "minItems": 1,
        "uniqueItems": true,
        "contains": { "const": "text" },
        "items": { "enum": ["text", "image"] }
      },
      "routing": { "$ref": "#/$defs/upstreamRouting" },
      "thinking_level": {
        "description": "How deeply a gemini or gemini_vertex tier thinks when the request names no level of its own. Omit it for the adapter's default: a structured request thinks at low, and a Flash-Lite keeps its own shallower default (minimal), which low RAISES. Gemini charges thinking to the same output ceiling as the answer. Gemini 3 or later only — a Gemini 2.5 answers the field with a 400, and gemini-3.1-pro-preview refuses minimal.",
        "enum": ["minimal", "low", "medium", "high"]
      }
    },
    "allOf": [
      { "$ref": "#/$defs/routingNeedsOpenRouter" },
      {
        "if":   { "properties": { "provider": { "const": "gemini_vertex" } } },
        "then": { "not": { "required": ["base_url"] } }
      },
      {
        "if":   { "required": ["location"] },
        "then": { "properties": { "provider": { "enum": ["gemini_vertex", "azure_openai"] } } }
      },
      {
        "if":   { "properties": { "provider": { "const": "gemini_vertex" } }, "required": ["provider", "location"] },
        "then": { "properties": { "location": { "pattern": "^(global|us|eu|[a-z]+-[a-z]+[0-9]{1,2})$" } } }
      },
      {
        "if":   { "properties": { "provider": { "const": "azure_openai" } }, "required": ["provider", "location"] },
        "then": { "properties": { "location": { "pattern": "^[A-Za-z][A-Za-z0-9]{2,30}$" } } }
      },
      {
        "if":   { "required": ["thinking_level"] },
        "then": { "properties": { "provider": { "enum": ["gemini", "gemini_vertex"] } } }
      }
    ]
  },
  "routingNeedsOpenRouter": {
    "description": "A routing block is OpenRouter's own fields, so a lane may declare one only when it is an openai_compatible binding, and a base_url it still writes must be an OpenRouter host. One clause for both lanes, so the chat tiers and the embeddings lane cannot come to disagree about which host that is. The host usually lives on providers.openai_compatible, which this schema cannot follow; the parser checks the resolved host. The pattern is case-insensitive because URL hosts are, and the parser lowercases the host before it compares.",
    "if": { "required": ["routing"] },
    "then": {
      "properties": {
        "provider": { "const": "openai_compatible" },
        "base_url": { "pattern": "^[Hh][Tt][Tt][Pp][Ss]?://([^/]*\\.)?[Oo][Pp][Ee][Nn][Rr][Oo][Uu][Tt][Ee][Rr]\\.[Aa][Ii](:[0-9]+)?(/|$)" }
      },
      "required": ["provider"]
    }
  },
  "upstreamRouting": {
    "description": "How OpenRouter serves this tier: OpenRouter's own request fields, provider (which hosts and how) and reasoning (how hard the model thinks). OpenRouter fronts many inference hosts per model, and its own default picks among them weighted by the inverse square of price — so one model id is served at fp4 on one call and at bf16 on the next, with latency to match. Valid ONLY on an openai_compatible binding whose base_url is an OpenRouter host. OMIT the block to inherit the product default (sort: throughput, quantizations: [fp16, bf16], require_parameters: true — reliability over price); write an empty object to opt out and take the broker's own price-weighted routing. The host filters and privacy keys (x-placement: connection) are set on providers.openai_compatible.upstream; a seed that writes them on a tier has them lifted there, and the settings API refuses them on a tier unless they repeat the connection's own. The older flat spelling (upstreamRoutingFlat) is still read.",
    "anyOf": [
      { "$ref": "#/$defs/upstreamRoutingNested" },
      { "$ref": "#/$defs/upstreamRoutingFlat" }
    ]
  },
  "upstreamRoutingNested": {
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "provider":  { "$ref": "#/$defs/openRouterProvider" },
      "reasoning": { "$ref": "#/$defs/openRouterReasoning" }
    }
  },
  "openRouterProvider": {
    "description": "OpenRouter's provider request object. Each key is sent as written; an absent key leaves the broker's own behaviour.",
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "order": {
        "description": "Host slugs to try first, in this order, before the broker's own ranking. Soft: with allow_fallbacks the rest are still tried.",
        "type": "array", "minItems": 1, "uniqueItems": true, "items": { "type": "string" },
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "only": {
        "description": "Allowlist of upstream host slugs; a base slug matches every region and variant, a full slug such as deepinfra/turbo pins one endpoint. A HARD filter, and the residency pin.",
        "type": "array", "minItems": 1, "uniqueItems": true, "items": { "type": "string" },
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "connection"
      },
      "ignore": {
        "description": "Blocklist of upstream host slugs. A HARD filter, for excluding one endpoint measured bad rather than for choosing among the rest.",
        "type": "array", "minItems": 1, "uniqueItems": true, "items": { "type": "string" },
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "connection"
      },
      "allow_fallbacks": {
        "description": "Whether the broker may switch hosts when the chosen one fails. Omit to keep its own default of true; false trades availability for the certainty of one host.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "connection"
      },
      "require_parameters": {
        "description": "Route only to hosts supporting every parameter the request carries, so a structured-output call never reaches a host that ignores response_format.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "data_collection": {
        "description": "deny keeps the request off hosts that may store or train on prompts; allow (the broker's default) permits them.",
        "enum": ["allow", "deny"],
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "connection"
      },
      "zdr": {
        "description": "Zero data retention: only hosts that keep no copy of the prompt or the answer may serve the request.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/guides/features/zdr", "x-placement": "connection"
      },
      "enforce_distillable_text": {
        "description": "Only models whose licence allows their output to be used to train other models.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "connection"
      },
      "quantizations": {
        "description": "Serving precisions a host may use. A HARD filter, and what makes repeated calls comparable: two answers from one model id at fp4 and at bf16 are two different models for every purpose except billing.",
        "type": "array", "minItems": 1, "uniqueItems": true,
        "items": { "enum": ["int4", "int8", "fp4", "mxfp4", "nvfp4", "fp6", "fp8", "mxfp8", "fp16", "bf16", "fp32", "unknown"] },
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "sort": {
        "description": "Order candidate hosts by throughput, price or latency. The lever that collapses the latency tail, and it disables the broker's load balancing, which is the trade. Write {by, partition: none} to sort across every model of a fallback list at once.",
        "oneOf": [
          { "enum": ["throughput", "price", "latency"] },
          {
            "type": "object", "additionalProperties": false, "required": ["by"],
            "properties": {
              "by": { "enum": ["throughput", "price", "latency"] },
              "partition": { "enum": ["model", "none"] }
            }
          }
        ],
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "max_price": {
        "description": "The most a request may cost: USD per million prompt or completion tokens, or per request or image. Hosts above it are filtered out.",
        "type": "object", "additionalProperties": false,
        "properties": {
          "prompt": { "type": "number", "minimum": 0 },
          "completion": { "type": "number", "minimum": 0 },
          "request": { "type": "number", "minimum": 0 },
          "image": { "type": "number", "minimum": 0 }
        },
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "preferred_min_throughput": {
        "description": "Prefer hosts producing at least this many tokens per second: one number for every percentile, or {p50, p75, p90, p99}. SOFT: a slower host is moved down the list, never removed.",
        "$ref": "#/$defs/openRouterPercentiles",
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      },
      "preferred_max_latency": {
        "description": "Prefer hosts answering within this many seconds: one number for every percentile, or {p50, p75, p90, p99}. SOFT: it reorders and never excludes, so it cannot bound a tail on its own.",
        "$ref": "#/$defs/openRouterPercentiles",
        "x-doc-url": "https://openrouter.ai/docs/guides/routing/provider-selection", "x-placement": "tier"
      }
    }
  },
  "openRouterPercentiles": {
    "oneOf": [
      { "type": "number", "minimum": 0 },
      {
        "type": "object", "additionalProperties": false, "minProperties": 1,
        "properties": {
          "p50": { "type": "number", "minimum": 0 },
          "p75": { "type": "number", "minimum": 0 },
          "p90": { "type": "number", "minimum": 0 },
          "p99": { "type": "number", "minimum": 0 }
        }
      }
    ]
  },
  "openRouterReasoning": {
    "description": "OpenRouter's reasoning request object: how hard a reasoning model thinks. Unset leaves each host its own default. effort and max_tokens are two ways to set one budget, so only one may be written.",
    "type": "object",
    "additionalProperties": false,
    "not": { "required": ["effort", "max_tokens"] },
    "properties": {
      "effort": {
        "description": "The thinking budget as a level. Halves latency and cost at low, and cost a fifth of the certification score on a drafting task, so set it where throughput dominates.",
        "enum": ["max", "xhigh", "high", "medium", "low", "minimal", "none"],
        "x-doc-url": "https://openrouter.ai/docs/use-cases/reasoning-tokens", "x-placement": "tier"
      },
      "max_tokens": {
        "description": "The thinking budget in tokens, for models that take one.",
        "type": "integer", "minimum": 1,
        "x-doc-url": "https://openrouter.ai/docs/use-cases/reasoning-tokens", "x-placement": "tier"
      },
      "exclude": {
        "description": "Think, but leave the reasoning text out of the answer.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/use-cases/reasoning-tokens", "x-placement": "tier"
      },
      "enabled": {
        "description": "Turn thinking on at the model's default budget, or off on a model that allows it.",
        "type": "boolean",
        "x-doc-url": "https://openrouter.ai/docs/use-cases/reasoning-tokens", "x-placement": "tier"
      }
    }
  },
  "connectionUpstream": {
    "description": "Which upstream hosts may read every request on this provider, and under what privacy. Only the connection keys of openRouterProvider; how each tier is served stays on its routing. The flat spelling (only, ignore, allow_fallbacks at top level) is still read.",
    "anyOf": [
      {
        "type": "object", "additionalProperties": false,
        "properties": {
          "provider": {
            "type": "object", "additionalProperties": false,
            "properties": {
              "only":                     { "$ref": "#/$defs/openRouterProvider/properties/only" },
              "ignore":                   { "$ref": "#/$defs/openRouterProvider/properties/ignore" },
              "allow_fallbacks":          { "$ref": "#/$defs/openRouterProvider/properties/allow_fallbacks" },
              "zdr":                      { "$ref": "#/$defs/openRouterProvider/properties/zdr" },
              "data_collection":          { "$ref": "#/$defs/openRouterProvider/properties/data_collection" },
              "enforce_distillable_text": { "$ref": "#/$defs/openRouterProvider/properties/enforce_distillable_text" }
            }
          }
        }
      },
      { "$ref": "#/$defs/embeddingsRoutingFlat" }
    ]
  },
  "upstreamRoutingFlat": {
    "description": "The older flat spelling of upstreamRouting, still read at every door and written nested on the next save that needs a field it lacks. Which of a broker's upstream hosts may serve this tier. OpenRouter fronts many inference hosts per model, and its own default picks among them weighted by the inverse square of price — so one model id is served at fp4 on one call and at bf16 on the next, with latency to match. Valid ONLY on an openai_compatible binding whose base_url is an OpenRouter host; the parser refuses it anywhere else rather than send a vendor fields it never asked for. OMIT the block to inherit the product default (sort: throughput, quantizations: [fp16, bf16], require_parameters: true — reliability over price); write an empty object to opt out and take the broker's own price-weighted routing. Measured 2026-09-02 — see docs/explanation/openrouter-upstream-choice.md.",
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "sort": {
        "description": "Order candidate hosts by throughput, price or latency. This is the lever that collapses the latency tail, and it disables the broker's load balancing, which is the trade. throughput measured best; latency reached slower hosts; price is roughly what the unpinned default already does.",
        "enum": ["throughput", "price", "latency"]
      },
      "quantizations": {
        "description": "Serving precisions a host may use. A HARD filter, and what makes repeated calls comparable: two answers from one model id at fp4 and at bf16 are two different models for every purpose except billing.",
        "type": "array",
        "minItems": 1,
        "uniqueItems": true,
        "items": { "enum": ["int4", "int8", "fp4", "mxfp4", "nvfp4", "fp6", "fp8", "mxfp8", "fp16", "bf16", "fp32", "unknown"] }
      },
      "require_parameters": {
        "description": "Route only to hosts supporting every parameter the request carries. Belt-and-braces for a structured-output call: a soft preference already covers response_format most of the time, and this makes it a rule.",
        "type": "boolean"
      },
      "only": {
        "description": "Allowlist of upstream host slugs; a base slug matches every region and variant, a full slug such as deepinfra/turbo pins one endpoint. A HARD filter. Prefer sort — pinning by slug reaches the same host while throwing away the failover breadth a sort leaves intact.",
        "type": "array",
        "minItems": 1,
        "uniqueItems": true,
        "items": { "type": "string" }
      },
      "ignore": {
        "description": "Blocklist of upstream host slugs. A HARD filter, for excluding one endpoint measured bad rather than for choosing among the rest.",
        "type": "array",
        "minItems": 1,
        "uniqueItems": true,
        "items": { "type": "string" }
      },
      "allow_fallbacks": {
        "description": "Whether the broker may switch hosts when the chosen one fails. Omit to keep its own default of true; set false only when a compliance rule or a measurement run demands a single host, because it trades availability for certainty.",
        "type": "boolean"
      },
      "preferred_max_latency_p90": {
        "description": "Deprioritize hosts whose p90 latency over a rolling five-minute window exceeds this many seconds. SOFT: it reorders and never excludes, so it cannot bound a tail. Measured on its own it was worse than setting nothing — p90 43.7s, including one 231s call. Omit it, or 0, to leave it unset: once this binding has round-tripped through the settings store as JSON a written 0 and an absent key are the same value, so the runtime reads both as unset and this schema may not pretend otherwise.",
        "type": "number",
        "minimum": 0
      },
      "reasoning_effort": {
        "description": "Cap a reasoning model's thinking budget. Unset means each host applies its own default. Halves latency and cost, and cost a fifth of the certification score on a drafting task, so set it where throughput dominates rather than by default.",
        "enum": ["max", "xhigh", "high", "medium", "low", "minimal", "none"]
      }
    }
  },
  "embeddingsBinding": {
    "description": "The embeddings-lane binding: $defs/binding plus dimensions (a width only this lane has) and minus input (this lane sends no attachments). Two lanes with different fields, so each gets its own $def rather than one widened additionalProperties:false that would accept either field on either lane.",
    "type": "object",
    "additionalProperties": false,
    "required": ["provider"],
    "properties": {
      "provider": {
        "description": "fake | anthropic | ollama | vllm | openai_compatible | openai | gemini | gemini_vertex | azure_openai. The only place vendor names appear.",
        "enum": ["fake", "anthropic", "ollama", "vllm", "openai_compatible", "openai", "gemini", "gemini_vertex", "azure_openai"]
      },
      "model":    { "type": "string", "description": "Provider-native model id. ollama/vllm default to a Gemma-class model when omitted (A23)." },
      "base_url": { "type": "string", "description": "A separate embeddings server for this lane alone (vLLM serves one model per process). Empty ⇒ the provider's host (providers.<name>.base_url)." },
      "location": { "type": "string", "description": "gemini_vertex or azure_openai only: a location of this lane's own, since Vertex serves an embedding model at fewer locations than a chat model. Empty ⇒ the provider's (providers.gemini_vertex.location)." },
      "dimensions": { "type": "integer", "minimum": 0, "maximum": 2000, "description": "Vector width the provider is asked to emit. Optional; 0 or omitted defaults to 1536." },
      "routing": { "$ref": "#/$defs/embeddingsRouting" }
    },
    "allOf": [
      { "$ref": "#/$defs/routingNeedsOpenRouter" },
      {
        "if":   { "properties": { "provider": { "const": "gemini_vertex" } } },
        "then": { "not": { "required": ["base_url"] } }
      },
      {
        "if":   { "required": ["location"] },
        "then": { "properties": { "provider": { "enum": ["gemini_vertex", "azure_openai"] } } }
      },
      {
        "if":   { "properties": { "provider": { "const": "gemini_vertex" } }, "required": ["provider", "location"] },
        "then": { "properties": { "location": { "pattern": "^(global|us|eu|[a-z]+-[a-z]+[0-9]{1,2})$" } } }
      },
      {
        "if":   { "properties": { "provider": { "const": "azure_openai" } }, "required": ["provider", "location"] },
        "then": { "properties": { "location": { "pattern": "^[A-Za-z][A-Za-z0-9]{2,30}$" } } }
      }
    ]
  },
  "decisionsBinding": {
    "description": "The decisions-lane binding: a provider that answers the decision wire, its model and its endpoint. No input and no routing: the lane sends no attachments and the decisions endpoint takes no broker preferences.",
    "type": "object",
    "additionalProperties": false,
    "required": ["provider", "model"],
    "properties": {
      "provider": {
        "description": "jev (TypeSafe's own API; key TYPESAFE_API_KEY, required; base_url optional, default https://api.typesafe.ai/v1/systemone) | jev_compatible (any server on the Jev wire: a broker such as OpenRouter, or a self-hosted server; key JEV_COMPATIBLE_API_KEY, sent when set and never required; base_url required) | gemini_decision (Google's Decisions API on the Gemini Developer API v1beta; key GEMINI_API_KEY, the gemini provider's, required; base_url optional, default https://generativelanguage.googleapis.com/v1beta/decisions; no EU hosting: do not bind it under eu_hosted, and sovereign refuses it).",
        "enum": [__DECISION_PROVIDERS__]
      },
      "model":    { "type": "string", "minLength": 1, "description": "The decision model id, e.g. jev-1.13.0 on jev, typesafe/jev-1.13 on OpenRouter, or gemini-decision-1 on gemini_decision." },
      "base_url": { "type": "string", "description": "Deprecated here: set the endpoint on providers.<name>.base_url. Still accepted (the FULL decision endpoint URL, posted to as written) and lifted onto the provider when it names none." }
    }
  },
  "embeddingsRouting": {
    "description": "Which of a broker's upstream hosts may read the text this lane embeds, and under what privacy: the connection keys, which the lane may state for itself. The other upstreamRouting fields bound a completion's tail, which a single forward pass does not have. Valid only on an openai_compatible binding whose base_url is an OpenRouter host. Omit it to read the connection's.",
    "$ref": "#/$defs/connectionUpstream"
  },
  "embeddingsRoutingFlat": {
    "type": "object",
    "additionalProperties": false,
    "properties": {
      "only":            { "$ref": "#/$defs/upstreamRoutingFlat/properties/only" },
      "ignore":          { "$ref": "#/$defs/upstreamRoutingFlat/properties/ignore" },
      "allow_fallbacks": { "$ref": "#/$defs/upstreamRoutingFlat/properties/allow_fallbacks" }
    }
  }
}`

// routingDefs renders the $defs block with the tier names the contract declares
// and the providers and decision tasks the registry holds.
func routingDefs() (json.RawMessage, error) {
	tiers := ai.AllTiers()
	names := make([]string, len(tiers))
	for i, t := range tiers {
		names[i] = string(t)
	}
	var decisionTasks []string
	for _, task := range ai.DecisionTasks() {
		decisionTasks = append(decisionTasks, string(task))
	}
	raw := strings.ReplaceAll(routingDefsTemplate, "__TIERS__", quotedList(names))
	raw = strings.Replace(raw, "__DECISION_PROVIDERS__", quotedList(ai.DecisionProviders()), 1)
	raw = strings.Replace(raw, "__DECISION_TASKS__", quotedList(decisionTasks), 1)
	raw = strings.Replace(raw, "__PROVIDERS__", quotedList(ai.KnownProviders()), 1)
	// Validated here so a substitution bug fails generation rather than shipping
	// a schema no editor can load.
	if !json.Valid([]byte(raw)) {
		return nil, errors.New("gen-config: the routing $defs are not valid JSON")
	}
	return json.RawMessage(raw), nil
}

// quotedList is names as JSON string literals, comma-separated, for an enum
// the template leaves a placeholder for.
func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = fmt.Sprintf("%q", name)
	}
	return strings.Join(quoted, ", ")
}

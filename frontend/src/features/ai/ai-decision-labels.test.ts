// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { UNKNOWN_VALUE_LABEL } from "../../lib/labelfor";
import {
  callCodeName,
  callCodeTone,
  decisionSkipLabel,
  gaveUpLabel,
  isKnownCallCode,
  KNOWN_CALL_CODES,
} from "./ai-decision-labels";

const t = (key: keyof typeof en) => en[key];

// The codes are the server's, read from the Go that files them. A code added
// there without words here fails this test rather than reading "Failed".
function filedCodes(): { codes: string[]; returns: number } {
  const here = dirname(fileURLToPath(import.meta.url));
  const ai = join(here, "../../../../backend/internal/modules/ai");
  const constants = new Map<string, string>();
  for (const file of ["callsentinels.go", "callstore.go"]) {
    const source = readFileSync(join(ai, file), "utf8");
    for (const [, name, value] of source.matchAll(
      /\b(sentinel[A-Z]\w*)\s*=\s*"([a-z_]+)"/g,
    )) {
      constants.set(name, value);
    }
  }
  const store = readFileSync(join(ai, "callstore.go"), "utf8");
  const start = store.indexOf("func classifyError(");
  const body = store.slice(start, store.indexOf("\n}\n", start));
  const returns = [...body.matchAll(/\breturn\s+(\S+)/g)].map(([, value]) =>
    value.startsWith('"')
      ? value.slice(1, -1)
      : (constants.get(value) ?? value),
  );
  return { codes: returns.filter(Boolean), returns: returns.length };
}

describe("call codes", () => {
  it("has words for every code the server files on a call", () => {
    const { codes, returns } = filedCodes();
    expect(codes.length).toBe(returns - 1);
    expect(codes).toEqual(
      expect.arrayContaining([
        "budget_deferred",
        "metering_failed",
        "budget_unavailable",
        "request_failed",
        "timeout",
        "canceled",
        "provider_quota",
        "provider_throttled",
        "provider_refused",
        "output_withheld",
        "request_rejected",
        "output_rejected",
        "provider_error",
      ]),
    );
    for (const code of codes) {
      expect(KNOWN_CALL_CODES, code).toContain(code);
      expect(callCodeName(code, t), code).toMatch(/\p{L}/u);
      expect(callCodeName(code, t)).not.toBe(t("aicalls.outcome.failed"));
      expect(gaveUpLabel(code, t), code).toMatch(/\p{L}/u);
      expect(gaveUpLabel(code, t)).not.toBe(code);
    }
  });

  it("warns, not fails, on a call that was served or put off", () => {
    expect(callCodeTone("metering_failed")).toBe("warning");
    expect(callCodeTone("budget_deferred")).toBe("warning");
    expect(callCodeTone("provider_error")).toBe("danger");
  });

  it("quotes a code nobody named rather than calling it a known failure", () => {
    expect(isKnownCallCode("provider_melted")).toBe(false);
    expect(gaveUpLabel("provider_melted", t)).toBe("provider_melted");
  });
});

// The reasons the server stamps when a task skips its decision step, read
// from the Go constants so a new reason without words fails here.
function skipReasons(): string[] {
  const here = dirname(fileURLToPath(import.meta.url));
  const source = readFileSync(
    join(here, "../../../../backend/internal/modules/ai/decide.go"),
    "utf8",
  );
  return [...source.matchAll(/\bDecisionSkip\w+\s*=\s*"([a-z_]+)"/g)].map(
    ([, reason]) => reason,
  );
}

describe("decision skip reasons", () => {
  it("has words of its own for every reason the server stamps", () => {
    const reasons = skipReasons();
    expect(reasons).toEqual(
      expect.arrayContaining([
        "unbound",
        "split_mail_hosts",
        "mail_outside_eu",
      ]),
    );
    const labels = reasons.map((reason) =>
      decisionSkipLabel(
        reason as Parameters<typeof decisionSkipLabel>[0],
        "capture_classify",
        t,
      ),
    );
    expect(labels).not.toContain(en[UNKNOWN_VALUE_LABEL]);
    expect(new Set(labels).size).toBe(reasons.length);
  });

  it("says mail assessment stops without a decision model while other tasks run on", () => {
    expect(decisionSkipLabel("unbound", "mail_assessment", t)).toBe(
      en["aiAdmin.decisionSkip.mailUnbound"],
    );
    expect(decisionSkipLabel("unbound", "capture_classify", t)).toBe(
      en["aiAdmin.decisionSkip.unbound"],
    );
  });
});

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { type Locale, translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { sendStillUnknown } from "./mailsending";
import {
  ProblemError,
  problemMessageOf,
  problemStatus,
  throwProblemOr,
} from "./problem";
import { problemWithoutBody } from "./problembody";

function thrownFor(problem: unknown, httpStatus: number): unknown {
  try {
    return throwProblemOr(problem, "Not sent.", httpStatus);
  } catch (error) {
    return error;
  }
}

it.each([
  ["a body that only states its status", { status: 502 }, 502, "Not sent."],
  ["a proxy's page", "<html></html>", 502, "Not sent."],
  ["a body of null", null, 500, "Not sent."],
  ["a code with nothing in it", { code: "" }, 502, "Not sent."],
  ["the server's own words", { status: 409, title: "Taken" }, 409, "Taken"],
])("words %s, and names its status", (_, problem, status, words) => {
  const thrown = thrownFor(problem, status);

  expect(thrown).toBeInstanceOf(ProblemError);
  expect(thrown).toHaveProperty("message", words);
  expect(problemStatus(thrown)).toBe(status);
});

it("keeps a code with no words, so a surface can still act on it", () => {
  expect(thrownFor({ code: "already_sent" }, 409)).toMatchObject({
    problem: { code: "already_sent" },
  });
});

it.each([403, 404, 413])(
  "never asks again after a send a proxy refused with an empty %s",
  (status) => {
    const refused = thrownFor(problemWithoutBody(status), status);

    expect(sendStillUnknown(0, refused)).toBe(false);
  },
);

it("asks again after a send nothing answered", () => {
  expect(sendStillUnknown(9, new TypeError("Failed to fetch"))).toBe(true);
});

it("stops asking after five tries of a send answered with an empty 502", () => {
  const answered = thrownFor(problemWithoutBody(502), 502);

  expect(sendStillUnknown(4, answered)).toBe(true);
  expect(sendStillUnknown(5, answered)).toBe(false);
});

// The first request may still run behind it, so the draft stays locked.
it.each([
  ["page", "<html></html>"],
  ["own JSON", { message: "Endpoint request timed out" }],
  ["own problem JSON", { type: "about:blank", message: "Timed out" }],
])("keeps asking after a send a gateway answers with its %s", (_, body) => {
  expect(sendStillUnknown(9, thrownFor(body, 504))).toBe(true);
});

it.each(["en", "de", "vi"] as const)(
  "shows the surface's sentence to a reader in %s",
  (locale: Locale) => {
    const t = Object.assign((key: MessageKey) => translate(locale, key), {
      locale,
    });
    const sentence = t("lawfulBasis.askFailed");
    try {
      throwProblemOr("<html></html>", sentence, 502);
    } catch (error) {
      expect(problemMessageOf(error, t)).toBe(sentence);
    }
    expect.assertions(1);
  },
);

/** @vitest-environment happy-dom */
import { cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { en as englishCopy } from "../i18n/en";
import { ConnectivityError, RequestTimeoutError } from "./connectivity";
import {
  accessRefused,
  EmptySuccessError,
  isConsentNotGranted,
  isGone,
  logUnexpectedError,
  ProblemError,
  problemExistingId,
  problemFieldErrors,
  problemFieldErrorsOf,
  problemFieldSentencesOf,
  problemMessage,
  problemMessageOf,
  problemStatus,
  refusalSentences,
  refusedForGood,
  throwProblem,
  unwrap,
  writeMayHaveLanded,
} from "./problem";

const t = (key: Parameters<typeof translate>[1]) => translate("en", key);

afterEach(() => {
  cleanup();
  window.location.hash = "";
  // Unconditionally, not at the end of the case that installed a spy. A case
  // that fails its assertion never reaches its own teardown. A leaked console
  // spy then silences the rest of the file, which looks like a suite that passes.
  vi.restoreAllMocks();
});

describe("problemExistingId", () => {
  it("extracts existing_id + code from a duplicate problem", () => {
    expect(
      problemExistingId({
        code: "duplicate_email",
        details: { existing_id: "01ABC" },
      }),
    ).toEqual({ id: "01ABC", code: "duplicate_email" });
  });

  it("returns null when there is no existing_id", () => {
    expect(
      problemExistingId({ code: "duplicate_email", details: {} }),
    ).toBeNull();
    expect(problemExistingId({ title: "nope" })).toBeNull();
    expect(problemExistingId(null)).toBeNull();
  });
});

describe("problemMessage", () => {
  // httperr.Duplicate sends one fixed API sentence for every key it guards,
  // which names neither the field nor the record that holds it.
  it("names what a duplicate refusal collided with, not the API's sentence", () => {
    const message = problemMessage(
      {
        status: 409,
        code: "duplicate_email",
        detail: "a live record with this key already exists",
        details: { existing_id: "01ABC" },
      },
      t,
    );
    expect(message).toBe(englishCopy["common.duplicate.email"]);
  });

  // An object-RBAC denial and a read-share denial both arrive with the sentinel
  // string. It names neither the authority the reader holds nor what would
  // widen it. Catalog copy replaces it.
  it("translates a permission_denied refusal instead of echoing the sentinel", () => {
    const message = problemMessage(
      { code: "permission_denied", detail: "permission denied" },
      t,
    );
    expect(message).toBe(t("common.permissionDenied"));
    expect(message).not.toBe("permission denied");
  });

  // One code, two authorities, and no wire field separating them: whatever the
  // server put in `detail`, the reader gets the copy that is true for both. A
  // branch that fell through to the detail for one of them would print a
  // sentence written for the other refusal.
  it("answers both denials with the same copy, whatever the server detailed", () => {
    const objectDenial = problemMessage(
      { code: "permission_denied", detail: "permission denied" },
      t,
    );
    const rowDenial = problemMessage(
      { code: "permission_denied", detail: "contact:update denied" },
      t,
    );
    expect(rowDenial).toBe(objectDenial);
  });

  // The gate's own wrapping, which is the other real producer of this code. Its
  // detail names the tool and the authority model's state, which an agent can
  // act on and a reader of this screen cannot. So the copy stands in for this
  // one too, and none of it reaches the screen.
  it("stands in for the admission gate's detail, and shows none of it", () => {
    const message = problemMessage(
      {
        code: "permission_denied",
        detail:
          "deal.advance cannot run here, because this server cannot check whose authority a call carries: permission denied",
      },
      t,
    );
    expect(message).toBe(t("common.permissionDenied"));
    expect(message).not.toContain("deal.advance");
  });

  // The wrapped form of the same sentinel, which `auth.Require` sends for every
  // object-RBAC denial. The prefix is the RBAC object and verb, internals no
  // client may be shown. They are no more use to a reader than the sentinel
  // after them, so this is the same nothing, spelled longer.
  it("stands in for a wrapped sentinel too, and never shows the object and verb", () => {
    const message = problemMessage(
      {
        code: "permission_denied",
        detail: "your role does not grant update on contact",
      },
      t,
    );
    expect(message).toBe(t("common.permissionDenied"));
    expect(message).not.toContain("your role does not grant update on contact");
  });

  it("keeps the server detail when no translator is given", () => {
    expect(
      problemMessage({
        code: "version_skew",
        detail: "record changed elsewhere",
      }),
    ).toBe("record changed elsewhere");
    expect(
      problemMessage({
        code: "permission_denied",
        detail: "permission denied",
      }),
    ).toBe("permission denied");
  });

  it("keeps an unknown English API detail for an English reader", () => {
    expect(
      problemMessage({ code: "conflict", detail: "name already taken" }, t),
    ).toBe("name already taken");
  });

  it("says a lost version race in the reader's language", () => {
    const german = (key: Parameters<typeof translate>[1]) =>
      translate("de", key);
    expect(
      problemMessage(
        {
          code: "version_skew",
          detail: englishCopy["common.versionSkew"],
        },
        german,
      ),
    ).toBe(german("common.versionSkew"));
  });

  it("says why a booked meeting cannot become date-only", () => {
    const refusal = {
      code: "validation_error",
      detail: "a booked meeting holds an hour of its host's calendar",
      details: {
        errors: [
          {
            field: "occurred_precision",
            code: "day_holds_host_slot",
            message: "a booked meeting holds an hour of its host's calendar",
          },
        ],
      },
    };
    expect(problemMessage(refusal, t)).toBe(t("activity.dayHoldsHostSlot"));
  });
});

// The 422 shape httperr.Validation emits: the top-level code is always
// "validation_error", so the rule a caller keys on lives only here.
describe("problemFieldErrors", () => {
  it("reads the field, code, and message the server asserted", () => {
    expect(
      problemFieldErrors({
        code: "validation_error",
        detail: "one addressee at a time",
        details: {
          errors: [
            {
              field: "recipients",
              code: "invalid",
              message: "one addressee at a time",
            },
          ],
        },
      }),
    ).toEqual([
      {
        field: "recipients",
        code: "invalid",
        message: "one addressee at a time",
      },
    ]);
  });

  it("reads nothing out of a body that carries no field errors", () => {
    expect(problemFieldErrors({ code: "consent_not_granted" })).toEqual([]);
    expect(
      problemFieldErrors({
        code: "validation_error",
        details: { errors: "not a list" },
      }),
    ).toEqual([]);
    expect(problemFieldErrors(null)).toEqual([]);
    expect(problemFieldErrors("nope")).toEqual([]);
  });

  it("reads nothing out of a problem that is not a validation error", () => {
    // `details` is a free-form extension any problem may carry. A gateway or
    // dependency failure may spell an `errors` array without the server
    // asserting a rule about a submitted field. Reading it as one would turn an
    // unrelated fault into an actionable send refusal.
    expect(
      problemFieldErrors({
        code: "internal",
        details: {
          errors: [
            {
              field: "recipients",
              code: "invalid",
              message: "one addressee at a time",
            },
          ],
        },
      }),
    ).toEqual([]);
  });

  it("drops an entry that does not name a field, a code, and a message", () => {
    // A half-formed entry cannot be matched on, and filling its holes with
    // empty strings would let a caller key on a rule nobody asserted.
    expect(
      problemFieldErrors({
        code: "validation_error",
        details: {
          errors: [
            { field: "recipients", code: "invalid" },
            { code: "invalid", message: "one at a time" },
            null,
          ],
        },
      }),
    ).toEqual([]);
  });

  it("claims field errors only off a failure that carries a server problem", () => {
    const problem = {
      code: "validation_error",
      details: {
        errors: [{ field: "to", code: "invalid_address", message: "fix" }],
      },
    };
    let thrown: unknown;
    try {
      throwProblem(problem);
    } catch (error) {
      thrown = error;
    }
    expect(problemFieldErrorsOf(thrown)).toEqual([
      { field: "to", code: "invalid_address", message: "fix" },
    ]);
    expect(problemFieldErrorsOf(new Error("network down"))).toEqual([]);
    expect(problemFieldErrorsOf(problem)).toEqual([]);
  });
});

describe("unwrap", () => {
  const response = new Response();

  it("answers the data of a call that succeeded", () => {
    expect(unwrap({ data: { id: "c1" }, response })).toEqual({ id: "c1" });
  });

  it("throws the problem with the status the response came with", () => {
    const problem = { code: "not_found", detail: "contact c1 not found" };
    const thrown = (run: () => unknown): unknown => {
      try {
        run();
      } catch (error) {
        return error;
      }
      return undefined;
    };
    const fromUnwrap = thrown(() => unwrap({ error: problem, response }));
    const fromThrowProblem = new ProblemError(problem, undefined, 200);
    expect(fromUnwrap).toBeInstanceOf(ProblemError);
    expect(fromUnwrap).toEqual(fromThrowProblem);
    expect(fromUnwrap instanceof ProblemError && fromUnwrap.problem).toBe(
      problem,
    );
  });
});

describe("isConsentNotGranted", () => {
  it("detects the consent gate 409 code", () => {
    expect(isConsentNotGranted({ code: "consent_not_granted" })).toBe(true);
    expect(isConsentNotGranted({ code: "version_skew" })).toBe(false);
    expect(isConsentNotGranted(null)).toBe(false);
    expect(isConsentNotGranted("nope")).toBe(false);
  });
});

// The display side of the same rule: what a caught failure is allowed to say.
// A server problem states a cause the reader can act on. A rejected fetch or a
// bug in a handler states our internals in wording nobody wrote for a user. At
// the point of rendering the two look alike unless the type is checked here.
describe("problemMessageOf", () => {
  it("keeps English problem detail for the English reader", () => {
    expect(
      problemMessageOf(new ProblemError({ detail: "email taken" }), t),
    ).toBe("email taken");
  });

  it("never repeats the words of a bare Error", () => {
    const bug = new TypeError("Cannot read properties of undefined");
    expect(problemMessageOf(bug, t)).toBe(t("common.errorNoCause"));
    expect(problemMessageOf(bug, t)).not.toContain(bug.message);
  });

  it("never repeats the words of a thrown non-Error either", () => {
    for (const thrown of ["boom", { detail: "not a ProblemError" }, null]) {
      expect(problemMessageOf(thrown, t)).toBe(t("common.errorNoCause"));
    }
  });

  it("answers a problem body carrying no reader text with the shared line", () => {
    // A proxy 502, or a refusal the server sent no body with, reaches the
    // client as a ProblemError all the same. "request failed" is the message
    // that error carries into a stack trace. It is a developer's words, in one
    // language, and not a sentence anybody wrote for a reader.
    for (const body of [undefined, {}, "<html>502 Bad Gateway</html>", 42]) {
      expect(problemMessageOf(new ProblemError(body), t)).toBe(
        t("common.errorNoCause"),
      );
    }
  });

  it("keeps an English server title for the English reader", () => {
    // The line above must not become a way to lose a real detail. A body with
    // a detail, or with only a title, still speaks for itself. A blank detail
    // is not words and would render an empty error state, so the reader gets
    // the title behind it.
    expect(
      problemMessageOf(new ProblemError({ title: "Seat expired" }), t),
    ).toBe("Seat expired");
    expect(
      problemMessageOf(
        new ProblemError({ detail: "  ", title: "Seat expired" }),
        t,
      ),
    ).toBe("Seat expired");
  });

  it("says in the reader's language that the host's calendar could not be read", () => {
    const refusal = new ProblemError({
      code: "calendar_unavailable",
      status: 502,
      detail: "The server's English sentence",
    });
    for (const locale of ["en", "de", "vi"] as const) {
      const line = problemMessageOf(refusal, (key) => translate(locale, key));
      expect(line).toBe(translate(locale, "scheduling.calendarUnavailable"));
    }
    expect(problemMessageOf(refusal, t)).not.toBe("Internal Server Error");
  });

  // The wire shape httperr.Validation sends: the top-level code is
  // `validation_error` and the module's own code rides only on the field fault.
  it("says in the reader's language that a win needs its reason, from the field fault's code", () => {
    const refusal = new ProblemError({
      code: "validation_error",
      status: 422,
      detail: "validation failed",
      details: {
        errors: [
          {
            field: "won_without_contract_reason",
            code: "win_evidence_required",
            message:
              "a won deal needs a signed contract with its paper attached, or a reason why there is none (imported, purchase_order)",
          },
        ],
      },
    });
    for (const locale of ["en", "de", "vi"] as const) {
      const line = problemMessageOf(refusal, (key) => translate(locale, key));
      expect(line).toBe(translate(locale, "deals.winEvidenceRequired"));
      expect(line).not.toContain("purchase_order");
    }
  });

  it("says in the reader's language the next step the legal review state asks for", () => {
    const serverSentence =
      "this stage needs legal's approval, and the review is still waiting for an answer";
    const refusal = (params?: Record<string, string>) =>
      new ProblemError({
        code: "validation_error",
        status: 422,
        detail: "validation failed",
        details: {
          errors: [
            {
              field: "to_stage_id",
              code: "legal_review_required",
              message: serverSentence,
              ...(params ? { params } : null),
            },
          ],
        },
      });
    const cases: [Record<string, string> | undefined, MessageKey][] = [
      [{ review_state: "none" }, "legalReview.advanceRefused"],
      [{ review_state: "pending" }, "legalReview.advanceRefused.pending"],
      [
        { review_state: "changes_needed" },
        "legalReview.advanceRefused.changesNeeded",
      ],
      [
        { review_state: "terms_changed" },
        "legalReview.advanceRefused.termsChanged",
      ],
      // An older server names no state, and a newer one may name an unknown one.
      [undefined, "legalReview.advanceRefused"],
      [{ review_state: "escalated" }, "legalReview.advanceRefused"],
    ];
    for (const [params, key] of cases) {
      for (const locale of ["en", "de", "vi"] as const) {
        const line = problemMessageOf(refusal(params), (k) =>
          translate(locale, k),
        );
        expect(line).toBe(translate(locale, key));
        expect(line).not.toBe(serverSentence);
      }
    }
  });

  it("prefers the surface's own copy for a failure the server never described", () => {
    expect(
      problemMessageOf(
        new Error("Failed to fetch"),
        t,
        t("settings.saveFailed"),
      ),
    ).toBe(t("settings.saveFailed"));
    // A server problem still speaks for itself. The fallback is for the case
    // where there is nothing to say, not a way to overwrite the server.
    expect(
      problemMessageOf(
        new ProblemError({ detail: "budget exhausted" }),
        t,
        t("settings.saveFailed"),
      ),
    ).toBe("budget exhausted");
  });
});

describe("problemMessageOf, for a request that never reached Margince", () => {
  const refused = (
    outage: "offline" | "unreachable",
    method: string,
    unsent = false,
  ) =>
    new ConnectivityError(
      outage,
      new Request("https://test.local/v1/notes", { method }),
      new TypeError("Failed to fetch"),
      unsent,
    );

  it("says a write the device never sent was not saved", () => {
    expect(problemMessageOf(refused("offline", "POST", true), t)).toBe(
      t("connectivity.unsaved.offline"),
    );
  });

  // A connection cut after the request left may still have landed it, and a
  // blind retry would then write it twice.
  it("says a write cut off in flight may have been saved, and to check first", () => {
    expect(problemMessageOf(refused("offline", "POST"), t)).toBe(
      t("connectivity.uncertain.offline"),
    );
    expect(problemMessageOf(refused("unreachable", "PATCH"), t)).toBe(
      t("connectivity.uncertain.unreachable"),
    );
  });

  it("names the outage over a surface's own copy, which cannot know it", () => {
    expect(
      problemMessageOf(
        refused("unreachable", "DELETE"),
        t,
        t("settings.saveFailed"),
      ),
    ).toBe(t("connectivity.uncertain.unreachable"));
  });

  it("leaves a read on the ordinary line: it saved nothing and runs again", () => {
    expect(problemMessageOf(refused("offline", "GET", true), t)).toBe(
      t("common.errorNoCause"),
    );
    expect(
      problemMessageOf(refused("offline", "GET"), t, t("settings.saveFailed")),
    ).toBe(t("settings.saveFailed"));
  });
});

// The other half of that rule. Hiding a failure from the reader is only sound
// if the failure still exists somewhere an operator can read.
describe("logUnexpectedError", () => {
  it("keeps a failure the reader is only shown generic copy for", () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const bug = new TypeError("Cannot read properties of undefined");

    logUnexpectedError(bug);

    // The value itself, once: a message string would drop the stack that is
    // the only reason anyone opens the console for this.
    expect(logged).toHaveBeenCalledTimes(1);
    expect(logged).toHaveBeenCalledWith(bug);
  });

  it("stays silent for a failure the reader can already read", () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});

    logUnexpectedError(new ProblemError({ detail: "no seat" }));

    expect(logged).not.toHaveBeenCalled();
  });
});

function thrownBy(error: unknown, status: number): unknown {
  try {
    unwrap({ error, response: { status } });
  } catch (thrown) {
    return thrown;
  }
  return null;
}

describe("a success that carried no body", () => {
  it("throws rather than answering undefined, so the reader fails at the call", () => {
    expect(() => unwrap({ response: { status: 200 } })).toThrow(
      EmptySuccessError,
    );
  });

  it("keeps the statuses whose body is absent by the contract", () => {
    for (const status of [202, 204, 205, 304]) {
      expect(unwrap({ response: { status } })).toBeUndefined();
    }
  });

  it("leaves a result assembled by hand alone", () => {
    // No response means nothing was received, so there is no server answer to
    // judge. Fixtures and composed results read as they always did.
    expect(unwrap({})).toBeUndefined();
    expect(unwrap({ data: { id: "a" } })).toEqual({ id: "a" });
  });

  it("reports the problem first when a body carries one", () => {
    expect(() =>
      unwrap({ error: { title: "nope" }, response: { status: 500 } }),
    ).toThrow(/nope/);
  });

  it("does not call a failure with no body a success", () => {
    // A 404 or a 500 that carried nothing is a refusal, not a truncated
    // answer. Called an empty success it would read to the reader as a
    // broken server rather than the verdict it is.
    for (const status of [400, 404, 409, 500, 503]) {
      expect(() => unwrap({ response: { status } })).toThrow(ProblemError);
    }
  });

  it.each([
    // A proxy's 403 or 404 says nothing about the record or the reader's rights.
    { status: 403, read: 0, forGood: false, mayHaveLanded: false },
    { status: 404, read: 0, forGood: false, mayHaveLanded: false },
    { status: 413, read: 413, forGood: true, mayHaveLanded: false },
    { status: 503, read: 503, forGood: false, mayHaveLanded: true },
  ])(
    "carries the status of an empty $status, and acts on it as $read",
    ({ status, read, forGood, mayHaveLanded }) => {
      const thrown = thrownBy(undefined, status);
      expect(thrown).toBeInstanceOf(ProblemError);
      expect(thrown).toHaveProperty("httpStatus", status);
      expect(problemStatus(thrown)).toBe(read);
      expect(isGone(thrown) || accessRefused(thrown)).toBe(false);
      expect(refusedForGood(thrown)).toBe(forGood);
      expect(writeMayHaveLanded(thrown)).toBe(mayHaveLanded);
    },
  );
});

for (const locale of ["de", "vi"] as const) {
  it(`keeps unknown English API detail out of ${locale} reader copy`, () => {
    const local = Object.assign(
      (key: Parameters<typeof translate>[1]) => translate(locale, key),
      { locale },
    );
    const problem = {
      code: "unmapped",
      detail: "An English diagnostic",
      title: "Server failure",
    };
    expect(problemMessage(problem, local)).toBe(local("common.errorNoCause"));
    expect(problemMessageOf(new ProblemError(problem), local)).toBe(
      local("common.errorNoCause"),
    );
  });
}

describe("a field refusal read in the reader's language", () => {
  const german = Object.assign(
    (key: Parameters<typeof translate>[1]) => translate("de", key),
    { locale: "de" as const },
  );
  const refusal = (fault: Record<string, unknown>) =>
    new ProblemError({
      status: 422,
      code: "validation_error",
      detail: "an English sentence from the server",
      details: { errors: [fault] },
    });

  const unknownRule = () =>
    new ProblemError({
      status: 422,
      code: "validation_error",
      details: {
        errors: [
          {
            field: "note",
            // problem-code:unknown-field: exercises the generic fallback for an unknown server rule.
            code: "not_a_known_code",
            message: "bad note",
          },
        ],
      },
    });

  it("never says no cause was reported when the server named a field and a code", () => {
    const line = problemMessageOf(unknownRule(), german);
    expect(line).toBe(german("common.fieldInvalid"));
    expect(line).not.toBe(german("common.errorNoCause"));
  });

  it("names the field and its limit, with the number in the reader's grouping", () => {
    const line = problemMessageOf(
      refusal({
        field: "html",
        code: "too_long",
        message: "html is too long",
        max: 10000,
      }),
      german,
      undefined,
      { html: "HTML-Signatur" },
    );
    expect(line).toBe("HTML-Signatur: höchstens 10.000 Zeichen.");
  });

  it("says the limit without a field name when the screen has no label for it", () => {
    const line = problemMessageOf(
      refusal({ field: "html", code: "too_long", message: "x", max: 2000 }),
      german,
    );
    expect(line).toBe("Dieser Wert darf höchstens 2.000 Zeichen haben.");
  });

  it("says too long, without a number, for a server that sends no limit", () => {
    const line = problemMessageOf(
      refusal({ field: "html", code: "too_long", message: "x" }),
      german,
    );
    expect(line).toBe(german("common.valueTooLong"));
  });

  it("gives an English reader the same catalog copy for a length refusal", () => {
    const english = Object.assign(t, { locale: "en" as const });
    const line = problemMessageOf(
      refusal({ field: "html", code: "too_long", message: "x", max: 2000 }),
      english,
    );
    expect(line).toBe("This value is at most 2,000 characters.");
  });

  it("words the callout and the line under the field the same way", () => {
    const error = unknownRule();
    expect(problemFieldSentencesOf(error, "de").get("note")).toBe(
      problemMessageOf(error, german),
    );
  });

  it("still says no cause was reported for a body with no field and no known code", () => {
    expect(
      problemMessageOf(
        new ProblemError({ status: 500, code: "internal", detail: "x" }),
        german,
      ),
    ).toBe(german("common.errorNoCause"));
  });
});

describe("refusalSentences", () => {
  const english = Object.assign(t, { locale: "en" as const });
  const fieldRefusal = (...faults: Record<string, unknown>[]) =>
    new ProblemError({
      status: 422,
      code: "validation_error",
      detail: "an English sentence from the server",
      details: { errors: faults },
    });

  it("puts each fault the form shows on its field and leaves the foot empty", () => {
    const { byField, rest } = refusalSentences(
      fieldRefusal({ field: "name", code: "required", message: "x" }),
      english,
      { name: "Name" },
    );
    expect(byField.get("name")).toBe("Name is required.");
    expect(rest).toBeNull();
  });

  it("keeps a fault on a field the form does not show for the foot", () => {
    const { byField, rest } = refusalSentences(
      fieldRefusal(
        { field: "name", code: "required", message: "x" },
        {
          field: "pipeline_id",
          code: "invalid_uuid",
          message: "pipeline_id must be a UUID",
        },
      ),
      english,
      { name: "Name" },
    );
    expect(byField.get("name")).toBe("Name is required.");
    expect(rest).toBe(englishCopy["common.fieldInvalid"]);
  });

  it("keeps the server's sentence at the foot when it names no wire key", () => {
    const { rest } = refusalSentences(
      fieldRefusal(
        { field: "name", code: "required", message: "x" },
        {
          field: "close_from",
          code: "range_inverted",
          message: "The range starts after it ends.",
        },
      ),
      english,
      { name: "Name" },
    );
    expect(rest).toBe("The range starts after it ends.");
  });

  it.each([
    ["beside a field the form shows", { name: "Name" }],
    ["with no field the form shows", {}],
  ])("says every fault on a field the form does not show, %s", (_, labels) => {
    const { rest } = refusalSentences(
      fieldRefusal(
        { field: "name", code: "required", message: "x" },
        {
          field: "close_from",
          code: "range_inverted",
          message: "Starts late.",
        },
        { field: "close_to", code: "range_inverted", message: "Ends early." },
      ),
      english,
      labels,
    );
    expect(rest).toContain("Starts late.");
    expect(rest).toContain("Ends early.");
  });

  it("words a fieldless refusal of a known code in that code's copy", () => {
    const { rest } = refusalSentences(
      new ProblemError({ status: 403, code: "permission_denied", detail: "x" }),
      english,
      {},
    );
    expect(rest).toBe(t("common.permissionDenied"));
  });

  it("words that foot fault in German, where no server sentence is shown", () => {
    const german = Object.assign(
      (key: Parameters<typeof translate>[1]) => translate("de", key),
      { locale: "de" as const },
    );
    const { rest } = refusalSentences(
      fieldRefusal(
        { field: "name", code: "required", message: "x" },
        { field: "pipeline_id", code: "invalid_uuid", message: "x" },
      ),
      german,
      { name: "Name" },
    );
    expect(rest).toBe(german("common.fieldInvalid"));
  });

  it("puts a conflict on the form's unique field, in the form's words", () => {
    const { byField, rest } = refusalSentences(
      new ProblemError({
        status: 409,
        code: "conflict",
        detail: "x: conflict",
      }),
      english,
      { name: "Name" },
      { conflict: { field: "name", sentence: t("tags.nameTaken") } },
    );
    expect(byField.get("name")).toBe(englishCopy["tags.nameTaken"]);
    expect(rest).toBeNull();
  });

  it("puts a conflict of the form's own code on its field, and no other", () => {
    const clash = (code: string) =>
      new ProblemError({ status: 409, code, detail: "an API sentence" });
    const options = {
      conflict: {
        field: "name",
        sentence: t("pipeline.nameTaken"),
        code: "pipeline_name_taken",
      },
    };
    expect(
      refusalSentences(
        clash("pipeline_name_taken"),
        english,
        {},
        options,
      ).byField.get("name"),
    ).toBe(t("pipeline.nameTaken"));
    const plain = refusalSentences(clash("conflict"), english, {}, options);
    expect(plain.byField.size).toBe(0);
    expect(plain.rest).toBe("an API sentence");
  });

  it("says a refusal with no field at the foot", () => {
    const { byField, rest } = refusalSentences(
      new ProblemError({ status: 403, code: "permission_denied", detail: "x" }),
      english,
      { name: "Name" },
    );
    expect(byField.size).toBe(0);
    expect(rest).toBe(t("common.permissionDenied"));
  });

  it("says nothing before a write is fieldRefusal", () => {
    expect(refusalSentences(null, english, {})).toEqual({
      byField: new Map(),
      rest: null,
    });
  });
});

describe("the refusals a screen words itself", () => {
  const codeRefusal = (code: string) =>
    new ProblemError({ status: 409, code, detail: "an API sentence" });
  for (const [code, key] of [
    ["email_taken", "users.emailTaken"],
    ["removed_member_email", "users.removedEmail"],
    ["deal_room_document_already_present", "room.docs.alreadyPresent"],
  ] as const) {
    for (const locale of ["en", "de", "vi"] as const) {
      it(`words ${code} in ${locale}`, () => {
        const reader = Object.assign(
          (k: Parameters<typeof translate>[1]) => translate(locale, k),
          { locale },
        );
        expect(problemMessageOf(codeRefusal(code), reader)).toBe(
          translate(locale, key),
        );
      });
    }
  }

  it("tells a reader of a lapsed offer where its date is changed", () => {
    const lapsed = new ProblemError({
      status: 422,
      code: "validation_error",
      detail:
        "the offer was valid until 2026-11-15; regenerate it with a later date",
      details: {
        errors: [
          {
            field: "valid_until",
            code: "offer_lapsed",
            message:
              "the offer was valid until 2026-11-15; regenerate it with a later date",
          },
        ],
      },
    });
    for (const locale of ["en", "de", "vi"] as const) {
      const reader = Object.assign(
        (k: Parameters<typeof translate>[1]) => translate(locale, k),
        { locale },
      );
      expect(problemMessageOf(lapsed, reader)).toBe(
        translate(locale, "offer.lapsed"),
      );
    }
    expect(problemMessageOf(lapsed, t)).toContain("Edit header");
  });
});

describe("writeMayHaveLanded", () => {
  const cut = (unsent: boolean) =>
    new ConnectivityError(
      "unreachable",
      new Request("https://test.local/v1/users", { method: "POST" }),
      new TypeError("Failed to fetch"),
      unsent,
    );

  it("counts a server failure, an empty success and a cut connection as maybe saved", () => {
    expect(writeMayHaveLanded(new ProblemError({ status: 500 }))).toBe(true);
    expect(writeMayHaveLanded(new ProblemError({ status: 504 }))).toBe(true);
    expect(writeMayHaveLanded(new EmptySuccessError(201))).toBe(true);
    expect(writeMayHaveLanded(cut(false))).toBe(true);
  });

  it("counts a write that got no usable answer as maybe saved", () => {
    expect(writeMayHaveLanded(new RequestTimeoutError("PATCH", "/x", 1))).toBe(
      true,
    );
    // What `fetch` rejects with while no surface watches the connection.
    expect(writeMayHaveLanded(new TypeError("Failed to fetch"))).toBe(true);
    // An answer cut short, or a page of a proxy's in its place.
    expect(writeMayHaveLanded(new SyntaxError("Unexpected end"))).toBe(true);
  });

  it.each([
    ["a page", "<html></html>"],
    ["JSON that names no status", { message: "Endpoint request timed out" }],
    ["nothing", undefined],
  ])(
    "reads a proxy answering with %s by the status it came with",
    (_, body) => {
      expect(writeMayHaveLanded(thrownBy(body, 504))).toBe(true);
      expect(writeMayHaveLanded(thrownBy(body, 413))).toBe(false);
    },
  );

  it("lets the status in the body win over the response's own", () => {
    expect(writeMayHaveLanded(thrownBy({ status: 409 }, 502))).toBe(false);
  });

  it("counts contention as maybe saved, since a write can commit in steps", () => {
    const contention = { status: 503, code: "write_contention" };
    expect(writeMayHaveLanded(new ProblemError(contention))).toBe(true);
  });

  it("counts nothing when nothing failed", () => {
    expect(writeMayHaveLanded(null)).toBe(false);
    expect(writeMayHaveLanded(undefined)).toBe(false);
  });

  it("counts a refusal and a write never sent as not saved", () => {
    expect(
      writeMayHaveLanded(
        new ProblemError({ status: 409, code: "email_taken" }),
      ),
    ).toBe(false);
    expect(writeMayHaveLanded(cut(true))).toBe(false);
    expect(writeMayHaveLanded(new Error("bug"))).toBe(false);
  });
});

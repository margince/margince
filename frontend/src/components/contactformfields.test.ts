// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { translate } from "../i18n";
import { ProblemError } from "../lib/problem";
import { contactEditFields, mapContactUpdate } from "./contactformfields";
import { fieldRefusals } from "./create.refusals";

const t = (key: string) => key;

describe("the greeting register on a contact edit", () => {
  it("offers formal, familiar and let Margince decide, and not on create", () => {
    const field = contactEditFields(t).find(
      (candidate) => candidate.key === "greeting_register",
    );
    expect(field?.type).toBe("select");
    expect(
      field && "options" in field ? field.options?.map((o) => o.value) : [],
    ).toEqual(["", "formal", "familiar"]);
  });

  it("saves the chosen register", () => {
    expect(
      mapContactUpdate({ full_name: "Dana", greeting_register: "formal" })
        .greeting_register,
    ).toBe("formal");
    expect(
      mapContactUpdate({ full_name: "Dana", greeting_register: "familiar" })
        .greeting_register,
    ).toBe("familiar");
  });

  it("clears the register when the blank option is chosen", () => {
    expect(
      mapContactUpdate({ full_name: "Dana", greeting_register: "" })
        .greeting_register,
    ).toBeNull();
  });

  it("leaves the register alone when the form never held it", () => {
    expect(
      mapContactUpdate({ full_name: "Dana" }).greeting_register,
    ).toBeUndefined();
  });
});

describe("a refused row on the contact edit form", () => {
  const english = Object.assign(
    (key: Parameters<typeof translate>[1]) => translate("en", key),
    { locale: "en" as const },
  );

  function refusedOn(...wire: [field: string, code: string][]) {
    const errors = wire.map(([field, code]) => ({
      field,
      code,
      message: `${field} refused`,
    }));
    const problem = { code: "validation_error", details: { errors } };
    return fieldRefusals(
      new ProblemError(problem, english),
      contactEditFields(english),
      english,
    );
  }

  it.each([
    ["phones[1].phone", "phone_needs_country_code", "phones", 1],
    ["phones[0].phone", "phone_malformed", "phones", 0],
    ["emails[2].email", "email_names_no_one", "emails", 2],
  ])("stands %s beside its list, naming its row", (field, code, list, row) => {
    const refused = refusedOn([field, code]);
    expect([...refused.byField.keys()]).toEqual([list]);
    expect(refused.allPlaced).toBe(true);
    expect([...refused.rows]).toEqual([[list, row]]);
  });

  it("names no row when the list is refused whole", () => {
    const refused = refusedOn(["emails", "address_erased"]);
    expect([...refused.byField.keys()]).toEqual(["emails"]);
    expect(refused.rows.size).toBe(0);
  });

  it("names no row when two rows of one list are refused", () => {
    const refused = refusedOn(
      ["phones[0].phone", "phone_malformed"],
      ["phones[2].phone", "phone_needs_country_code"],
    );
    expect([...refused.byField.keys()]).toEqual(["phones"]);
    expect(refused.rows.size).toBe(0);
  });

  it("keeps a row field no list holds at the foot", () => {
    const refused = refusedOn(["emails[0].phone", "phone_malformed"]);
    expect(refused.byField.size).toBe(0);
    expect(refused.allPlaced).toBe(false);
  });
});

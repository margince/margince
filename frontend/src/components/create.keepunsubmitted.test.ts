// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { keepUnsubmitted } from "./create";
import { keepUnsubmittedRows } from "./create.fields";

// A form whose save keeps it open for the next record lets the reader type
// while that save is out. Whether that typing survives is proven here.
describe("what survives a save on a form that stays open", () => {
  const defaults = { kind: "work" };

  it("clears a field still holding exactly what was sent", () => {
    const current = { full_name: "Dana Quick", kind: "work" };
    expect(keepUnsubmitted(current, current, defaults)).toEqual(defaults);
  });

  it("keeps a field the reader changed while the save was in flight", () => {
    const submitted = { full_name: "Dana Quick", title: "VP Finance" };
    const current = { full_name: "Sam Next", title: "VP Finance" };
    // The name is the NEXT contact's and stays; the title still belongs to the
    // record that just saved and goes.
    expect(keepUnsubmitted(current, submitted, defaults)).toEqual({
      kind: "work",
      full_name: "Sam Next",
    });
  });

  it("keeps a field that had no submitted counterpart at all", () => {
    // Typed into an empty box after the submit snapshot was taken.
    const submitted = { full_name: "Dana Quick" };
    const current = { full_name: "Dana Quick", email: "sam@next.test" };
    expect(keepUnsubmitted(current, submitted, defaults)).toEqual({
      kind: "work",
      email: "sam@next.test",
    });
  });

  it("never carries an empty value forward as if it were typed", () => {
    const submitted = { full_name: "Dana Quick", title: "" };
    const current = { full_name: "Dana Quick", title: "" };
    expect(keepUnsubmitted(current, submitted, defaults)).toEqual(defaults);
  });

  it("lets a kept value outrank the default for its own field", () => {
    const submitted = { kind: "work" };
    const current = { kind: "mobile" };
    expect(keepUnsubmitted(current, submitted, defaults)).toEqual({
      kind: "mobile",
    });
  });
});

describe("which rows survive a save on a form that stays open", () => {
  const sent = { phones: [{ phone: "111", kind: "work" }] };

  it("clears a row still holding exactly what was sent", () => {
    expect(keepUnsubmittedRows(sent, sent)).toEqual({});
  });

  it("keeps a row added or changed while the save was in flight", () => {
    const current = {
      phones: [
        { phone: "111", kind: "work" },
        { phone: "222", kind: "work" },
        { phone: "333", kind: "mobile" },
      ],
    };
    const changed = { phones: [{ phone: "111", kind: "mobile" }] };
    expect(keepUnsubmittedRows(current, sent)).toEqual({
      phones: [
        { phone: "222", kind: "work" },
        { phone: "333", kind: "mobile" },
      ],
    });
    expect(keepUnsubmittedRows(changed, sent)).toEqual(changed);
  });

  it("clears one sent row for each copy that was sent", () => {
    const current = {
      phones: [
        { phone: "111", kind: "work" },
        { phone: "111", kind: "work" },
      ],
    };
    expect(keepUnsubmittedRows(current, sent)).toEqual(sent);
  });
});

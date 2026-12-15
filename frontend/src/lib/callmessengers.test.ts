// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { messengerOf } from "./callmessengers";

describe("messengerOf", () => {
  it.each([
    ["whatsapp", "whatsapp"],
    ["telegram", "telegram"],
    ["zalo_oa", "zalo"],
    ["zalo_personal", "zalo"],
  ] as const)("reads %s as %s", (provider, messenger) => {
    expect(messengerOf(provider)).toBe(messenger);
  });

  it("names no messenger for a provider that only starts like one", () => {
    expect(messengerOf("zalopay")).toBeUndefined();
    expect(messengerOf("dispact")).toBeUndefined();
  });
});

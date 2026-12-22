/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { EMPTY_DRAFT } from "./onboarding";
import { ManualCompanyInterview } from "./onboarding-manual-interview";

function Interview({ brand = "" }: Readonly<{ brand?: string }>) {
  const [values, setValues] = useState({
    ...EMPTY_DRAFT.values,
    legal_name: "Brandt Automotive GmbH",
    registered_address: "Werkstraße 14, 70565 Stuttgart",
    display_name: brand,
  });
  return (
    <ManualCompanyInterview
      values={values}
      setField={(field, value) =>
        setValues((current) => ({ ...current, [field]: value }))
      }
      onPersist={() => {}}
      onBackToChoice={() => {}}
      onComplete={() => {}}
    />
  );
}

async function walkToTheBrandQuestion(
  user: ReturnType<typeof userEvent.setup>,
) {
  const brandQuestion = { name: en["ob.manual.display_name"] };
  while (!screen.queryByRole("heading", brandQuestion)) {
    await user.click(
      screen.queryByRole("button", { name: en["ob.manualNext"] }) ??
        screen.getByRole("button", { name: en["ob.manualLater"] }),
    );
  }
  return screen.getByRole<HTMLInputElement>("textbox", brandQuestion);
}

it("offers the brand from the legal name, and the writer can change it", async () => {
  const user = userEvent.setup();
  render(<Interview />, { wrapper: LocaleProvider });
  const brand = await walkToTheBrandQuestion(user);
  expect(brand.value).toBe("Brandt Automotive");
  await user.clear(brand);
  await user.type(brand, "Brandt");
  expect(brand.value).toBe("Brandt");
});

it("keeps a brand the writer has already given", async () => {
  const user = userEvent.setup();
  render(<Interview brand="Brandt Retrofit" />, { wrapper: LocaleProvider });
  const brand = await walkToTheBrandQuestion(user);
  expect(brand.value).toBe("Brandt Retrofit");
});

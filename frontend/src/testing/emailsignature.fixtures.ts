// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { meFixture } from "./mefixture";

/** A seat that wrote no signature, so a send closes with a greeting and its name. */
export const NO_SIGNATURE: components["schemas"]["EmailSignature"] = {
  body: "",
  html: "",
  title: "",
  phone: "",
  template_active: false,
};

export const CLOSING: components["schemas"]["EmailSignOff"] = {
  kind: "closing",
  text: `Best regards,\n${meFixture().user.display_name}`,
};

/** What the Email signature row of the Account page reads. */
export const SIGNATURE_ROUTES = {
  "GET /me/email-signature": () => Response.json(NO_SIGNATURE),
  "POST /emails:sign-off": () => Response.json(CLOSING),
};

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { displayDomain } from "./domaindisplay";

type Company = components["schemas"]["Company"];

// The scheme is noise in a chip, since every one of these is https. "https://"
// costs eight characters of a narrow row. A URL we cannot parse shows whole.
export function displayHost(url: string): string {
  try {
    return displayDomain(new URL(url).host.replace(/^www\./, ""));
  } catch {
    return url;
  }
}

// `website_url` is derived server-side from the primary domain row, and a
// company can carry the domain without it. Falling back to the row keeps the
// domain on those records, the one identifying fact the reader had.
export function companyWebsite(company: Company): string | undefined {
  const primaryDomain = (company.domains ?? []).find(
    (d) => d.is_primary,
  )?.domain;
  return (
    company.website_url ??
    (primaryDomain ? `https://${primaryDomain}` : undefined)
  );
}

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { de } from "../i18n/de";
import { en, type MessageKey } from "../i18n/en";
import type { Locale } from "../i18n/locale";
import { vi } from "../i18n/vi";

/**
 * The embedded views read the app's own catalogs, so copy-style and the
 * catalog checks read their words. The standalone build cuts each catalog to
 * the keys the views name (`scripts/vite-mcp-app-copy.ts`).
 */
export type McpAppKey = MessageKey;

export const MCP_APP_COPY: Readonly<
  Record<Locale, Readonly<Record<McpAppKey, string>>>
> = { en, de, vi };

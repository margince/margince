// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { de } from "../i18n/de";
import { en, type MessageKey } from "../i18n/en";
import type { Locale } from "../i18n/locale";
import { vi } from "../i18n/vi";
import type { McpAppPrefix } from "./copy-prefixes";

/**
 * The embedded views read the app's own catalogs, so copy-style and the
 * catalog checks read their words. The standalone build cuts each catalog to
 * the keys of `MCP_APP_PREFIXES` (`scripts/vite-mcp-app-copy.ts`).
 */
export type McpAppKey = Extract<MessageKey, `${McpAppPrefix}${string}`>;

export const MCP_APP_COPY: Readonly<
  Record<Locale, Readonly<Record<McpAppKey, string>>>
> = { en, de, vi };

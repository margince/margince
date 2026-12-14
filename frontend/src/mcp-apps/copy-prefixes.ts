// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * The catalog key families an embedded view may read: its own, and the app's
 * families whose words the views reuse. The standalone build keeps the keys of
 * these families, and `McpAppKey` admits the keys of these families.
 */
export const MCP_APP_PREFIXES = [
  "mcpApps.",
  "reporting.movement.",
  "review.",
  "analytics.cov",
] as const;

export type McpAppPrefix = (typeof MCP_APP_PREFIXES)[number];

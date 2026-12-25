// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  BadgeCheck,
  Bell,
  Blocks,
  BookOpen,
  Bot,
  Building2,
  Cable,
  CalendarDays,
  CircleUserRound,
  Gauge,
  Globe,
  HeartPulse,
  History,
  Info,
  KeyRound,
  Mail,
  Milestone,
  Network,
  Package,
  PenLine,
  Plug,
  RotateCcw,
  Scale,
  ScrollText,
  ShieldCheck,
  SlidersHorizontal,
  SquareKanban,
  Target,
  TextCursorInput,
  Upload,
  UserCog,
  UsersRound,
  Webhook,
  Zap,
} from "../../design-system/icons";
import type { Glyph } from "../../design-system/materialsymbols";
import { SparksGlyph } from "../../design-system/sparksmark";
import type { SettingsPageId } from "../../lib/settingscatalog";

/**
 * A glyph per catalog page: a line icon, or the sparks for the AI models.
 *
 * Here rather than in the catalog because the catalog is React-free by
 * construction — it is imported by a node test and a plain script, and one
 * icon import would end that. A page missing from this map is a TypeScript
 * error, so the table cannot fall behind the catalog silently.
 */
export const PAGE_ICONS: Readonly<Record<SettingsPageId, Glyph>> = {
  account: CircleUserRound,
  meetings: CalendarDays,
  voice: PenLine,
  agents: Bot,
  notifications: Bell,
  connections: Plug,
  company: Building2,
  authentication: KeyRound,
  members: UsersRound,
  teams: Network,
  roles: UserCog,
  seats: BadgeCheck,
  deals: SquareKanban,
  leads: Target,
  partners: Milestone,
  records: TextCursorInput,
  products: Package,
  capture: Mail,
  integrations: Webhook,
  "web-forms": Globe,
  knowledge: BookOpen,
  import: Upload,
  models: SparksGlyph,
  automations: Zap,
  usage: Gauge,
  mcp: Cable,
  "model-calls": ScrollText,
  privacy: ShieldCheck,
  jurisdiction: Scale,
  audit: History,
  "system-health": HeartPulse,
  configuration: SlidersHorizontal,
  extensions: Blocks,
  reset: RotateCcw,
  about: Info,
};

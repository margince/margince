import { EyeOff } from "lucide-react";
import type { ReactNode } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { Badge } from "./atoms";
import { useDetailTooltip } from "./tooltip";
import "./atoms.css";

// RBAC presentation primitives: how a principal's role and a withheld value
// read on screen. Presentation ONLY — the server's admission gates are the
// authority on what a role may do and what the wire discloses.

// The six seeded system roles (ADR-0110). A workspace-defined role shows the
// name its admin gave it, else its raw key: never invented copy.
const ROLE_LABEL_KEYS: Record<string, MessageKey> = {
  admin: "role.admin",
  management: "role.management",
  manager: "role.manager",
  rep: "role.rep",
  read_only: "role.readOnly",
  ops: "role.ops",
};

export function RoleBadge({
  roleKey,
  name,
}: Readonly<{ roleKey: string; name?: string }>) {
  const t = useT();
  const labelKey = ROLE_LABEL_KEYS[roleKey];
  return (
    <Badge tone="accent">{labelKey ? t(labelKey) : name || roleKey}</Badge>
  );
}

/**
 * A value this reader's role may not see: an eye with a line through it. A
 * screen reader hears "Hidden for your role", and a hover shows it in a tip.
 * One spelling of the refusal wherever a value is withheld, list cells too.
 */
export function WithheldMark({ className }: Readonly<{ className?: string }>) {
  const t = useT();
  const label = t("state.withheld");
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(label, false);
  return (
    <span
      ref={ref}
      className={className ? `withheld-mark ${className}` : "withheld-mark"}
      {...trigger}
    >
      <EyeOff aria-hidden />
      <span className="sr-only">{label}</span>
      {tip}
    </span>
  );
}

// A withheld value must read as "withheld", not "absent": omitting the node is
// indistinguishable from there being no data. Masking is presentation over
// values the wire already withholds, never a substitute for a server gate.
export function FieldGuard({
  mode,
  children,
}: Readonly<{ mode: "visible" | "masked"; children?: ReactNode }>) {
  return mode === "masked" ? <WithheldMark /> : children;
}

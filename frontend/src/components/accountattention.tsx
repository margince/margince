// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Button } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { ErrorLine } from "../design-system/errorline";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";

type Check = () => Promise<unknown>;
type Account = { id: string; name: string; attention: boolean; check?: Check };
const Register = createContext<((row: Account) => () => void) | null>(null);

// Rows own both the health verdict and the permission to run a check.
export function useAccountAttention(
  name: string,
  attention: boolean,
  check?: Check,
) {
  const id = useId();
  const register = useContext(Register);
  const latest = useRef(check);
  useLayoutEffect(() => {
    latest.current = check;
  }, [check]);
  const available = !!check;
  useEffect(
    () =>
      register?.({
        id,
        name,
        attention,
        check: available ? async () => latest.current?.() : undefined,
      }),
    [register, id, name, attention, available],
  );
  return id;
}

export function AccountAttention({
  children,
}: Readonly<{ children: ReactNode }>) {
  const [rows, setRows] = useState<Account[]>([]);
  const register = useCallback((row: Account) => {
    setRows((current) => [...current, row]);
    return () =>
      setRows((current) => current.filter((other) => other.id !== row.id));
  }, []);
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const attention = rows.filter((row) => row.attention);
  const checks = rows.flatMap((row) => (row.check ? [row.check] : []));
  const run = useMutation({
    retry: false,
    mutationFn: async () => {
      const results = await Promise.allSettled(checks.map((check) => check()));
      for (const result of results)
        if (result.status === "rejected") throw result.reason;
    },
  });
  return (
    <Register.Provider value={register}>
      {attention.length > 0 && (
        <Callout
          tone="warning"
          kind="standing"
          title={plural("messenger.needsAttention", attention.length, {
            count: formatNumber(attention.length, locale),
          })}
          actions={
            checks.length > 0 && (
              <Button pending={run.isPending} onClick={() => run.mutate()}>
                {t("messenger.checkAll")}
              </Button>
            )
          }
        >
          {attention.map((row) => (
            <Button
              key={row.id}
              variant="link"
              onClick={() => document.getElementById(row.id)?.focus()}
            >
              {row.name}
            </Button>
          ))}
          <ErrorLine error={run.error} />
        </Callout>
      )}
      {children}
    </Register.Provider>
  );
}

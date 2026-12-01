import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { throwProblem, unwrap } from "./problem";

// A colleague's own request to the owner of a record, read, sent and taken
// back. The handover and the edit access request differ only in their route.

export type RequestTarget<K extends string> = Readonly<{
  recordType: K;
  id: string;
}>;

type Answer<R> = Readonly<{
  data?: R;
  error?: unknown;
  response: Response;
}>;

/** The three calls a request route answers, typed by its own client. */
export type RequestRoute<K extends string, R> = Readonly<{
  read: (target: RequestTarget<K>) => Promise<Answer<R>>;
  send: (target: RequestTarget<K>) => Promise<Answer<R>>;
  withdraw: (target: RequestTarget<K>) => Promise<Answer<unknown>>;
}>;

export const ownerRequestKey = <K extends string>(
  name: string,
  recordType: K,
  id: string,
) => [name, recordType, id] as const;

export function useOwnerRequest<K extends string, R>(
  name: string,
  route: RequestRoute<K, R>,
  recordType: K,
  id: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: ownerRequestKey(name, recordType, id),
    enabled,
    queryFn: async (): Promise<R | null> => {
      const { data, error, response } = await route.read({ recordType, id });
      if (response.status === 204) return null;
      if (error) throwProblem(error);
      return data ?? null;
    },
  });
}

export function useOwnerRequestActions<K extends string, R>(
  name: string,
  route: RequestRoute<K, R>,
) {
  const queryClient = useQueryClient();
  const refresh = (target: RequestTarget<K>) =>
    queryClient.invalidateQueries({
      queryKey: ownerRequestKey(name, target.recordType, target.id),
    });
  const ask = useMutation({
    mutationFn: async (target: RequestTarget<K>) =>
      unwrap(await route.send(target)),
    onSuccess: (_, target) => refresh(target),
  });
  const withdraw = useMutation({
    mutationFn: async (target: RequestTarget<K>) => {
      const { error } = await route.withdraw(target);
      if (error) {
        throwProblem(error);
      }
    },
    onSuccess: (_, target) => refresh(target),
  });
  return { ask, withdraw };
}

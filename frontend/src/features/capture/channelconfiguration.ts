export function channelConnectionsNotConfigured(
  status: number,
  code: string | null | undefined,
): boolean {
  return (
    status === 503 &&
    (code === "channel_connections_not_configured" ||
      code === "channel_credentials_not_configured")
  );
}

/** The cache keys every reader of the company bots and of the Telegram
 *  Business links shares. */
export const CHANNEL_CONNECTIONS_KEY = ["channel-connections"] as const;
export const BUSINESS_LINKS_KEY = ["telegram-business-connections"] as const;

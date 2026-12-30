import { api } from "../api/client";
import { createQueryClient } from "../lib/queryclient";
import { sessionRefusalWatch } from "../lib/session";

export const queryClient = createQueryClient();
api.use(sessionRefusalWatch(queryClient));

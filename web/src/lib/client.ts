import createClient from "openapi-fetch";

import type { paths } from "../api/schema";

// Typed requests to the API; the web and the API share one host, so the base is the origin.
export const client = createClient<paths>({ baseUrl: "/" });

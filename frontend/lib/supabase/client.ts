import { createClient, type SupabaseClient } from "@supabase/supabase-js";

const projectURL = process.env.NEXT_PUBLIC_SUPABASE_URL?.trim();
const publishableKey = process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY?.trim();

function isProjectURL(value: string) {
  try {
    const url = new URL(value);
    const local = url.hostname === "localhost" || url.hostname === "127.0.0.1";
    return (
      (url.protocol === "https:" || (local && url.protocol === "http:")) &&
      !url.username && !url.password && url.pathname === "/" &&
      !url.search && !url.hash
    );
  } catch {
    return false;
  }
}

export const supabaseConfigured = Boolean(
  projectURL && isProjectURL(projectURL) && publishableKey?.startsWith("sb_publishable_"),
);

export const authCallbackPath = "/auth/callback/";

let client: SupabaseClient | undefined;

export function getSupabaseClient() {
  if (typeof window === "undefined" || !supabaseConfigured || !projectURL || !publishableKey) {
    return null;
  }

  client ??= createClient(projectURL, publishableKey, {
    auth: {
      flowType: "pkce",
      persistSession: true,
      autoRefreshToken: true,
      detectSessionInUrl: false,
    },
  });
  return client;
}

import { withMessage } from "@regle/rules";

// The url rule of Regle refuses local and private hosts, which a self-hosted service usually runs on.
export const serviceUrl = withMessage((v: unknown) => {
  if (!v) return true;
  if (!URL.canParse(String(v))) return false;
  const { protocol, username, password, search, hash } = new URL(String(v));
  return (
    /^https?:$/.test(protocol) && !(username || password || search || hash)
  );
}, "Enter an http:// or https:// address without a login or a query");

import { cookies } from "next/headers";

export async function getDevUserFromCookie(): Promise<string> {
  const store = await cookies();
  return store.get("dev_user")?.value ?? "";
}

import { ApiError } from "@/core/errors";
import { httpGet } from "@/core/http";
import { type User, userSchema } from "@/modules/auth";

export async function fetchCurrentUser(
  signal?: AbortSignal,
): Promise<User | null> {
  try {
    const payload = await httpGet<unknown>("/api/v1/auth/me", { signal });
    return userSchema.parse(payload);
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null;
    }
    throw error;
  }
}

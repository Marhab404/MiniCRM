import { httpPatch, httpPost, httpPut } from "@/core/http";
import {
  type ChangePasswordInput,
  type LoginInput,
  type RegisterInput,
  type UpdateProfileInput,
  type User,
  changePasswordSchema,
  loginSchema,
  registerSchema,
  updateProfileSchema,
  userSchema,
} from "@/modules/auth";

export async function registerUser(input: RegisterInput): Promise<User> {
  const valid = registerSchema.parse(input);
  const payload = await httpPost<unknown>("/api/v1/auth/register", valid);
  return userSchema.parse(payload);
}

export async function loginUser(input: LoginInput): Promise<User> {
  const valid = loginSchema.parse(input);
  const payload = await httpPost<unknown>("/api/v1/auth/login", valid);
  return userSchema.parse(payload);
}

export async function logoutUser(): Promise<void> {
  await httpPost<void>("/api/v1/auth/logout");
}

export async function updateProfile(input: UpdateProfileInput): Promise<User> {
  const valid = updateProfileSchema.parse(input);
  const payload = await httpPatch<unknown>("/api/v1/account/profile", valid);
  return userSchema.parse(payload);
}

export async function changePassword(
  input: ChangePasswordInput,
): Promise<void> {
  const valid = changePasswordSchema.parse(input);
  await httpPut<void>("/api/v1/account/password", valid);
}

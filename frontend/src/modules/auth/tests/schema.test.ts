import { describe, expect, it } from "vitest";
import {
  changePasswordSchema,
  loginSchema,
  registerSchema,
  updateProfileSchema,
} from "../schema";

describe("auth schemas", () => {
  it("validates register input", () => {
    expect(
      registerSchema.parse({
        name: "Alice",
        email: "alice@example.com",
        password: "password123",
      }).email,
    ).toBe("alice@example.com");

    expect(() =>
      registerSchema.parse({
        name: "Alice",
        email: "alice@example.com",
        password: "short",
      }),
    ).toThrow();
  });

  it("validates login and profile inputs", () => {
    expect(
      loginSchema.parse({
        email: "alice@example.com",
        password: "secret",
      }).email,
    ).toBe("alice@example.com");

    expect(() => updateProfileSchema.parse({ name: "   " })).toThrow();
  });

  it("rejects identical current and new password", () => {
    expect(() =>
      changePasswordSchema.parse({
        currentPassword: "password123",
        newPassword: "password123",
      }),
    ).toThrow();
  });
});

"use client";

import { ApiError } from "@/core/errors";
import { LoadingState, notify } from "@/core/ui";
import {
  AccountSettings,
  type ChangePasswordInput,
  LoginForm,
  type LoginInput,
  RegisterForm,
  type RegisterInput,
  type UpdateProfileInput,
  type User,
} from "@/modules/auth";
import { useRouter } from "next/navigation";
import {
  type ReactNode,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import {
  changePassword,
  loginUser,
  logoutUser,
  registerUser,
  updateProfile,
} from "./commands";
import { fetchCurrentUser } from "./queries";

interface AuthContextValue {
  user: User | null;
  isLoading: boolean;
  setUser: (user: User | null) => void;
  refreshUser: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);

  const refreshUser = useCallback(async () => {
    setIsLoading(true);
    try {
      const current = await fetchCurrentUser();
      setUser(current);
    } catch {
      setUser(null);
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    fetchCurrentUser(controller.signal)
      .then((current) => {
        setUser(current);
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") {
          return;
        }
        setUser(null);
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setIsLoading(false);
        }
      });

    return () => {
      controller.abort();
    };
  }, []);

  const value = useMemo(
    () => ({ user, isLoading, setUser, refreshUser }),
    [user, isLoading, refreshUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used within an AuthProvider");
  }
  return ctx;
}

export function ProtectedRoute({ children }: { children: ReactNode }) {
  const router = useRouter();
  const { user, isLoading } = useAuth();

  useEffect(() => {
    if (!isLoading && !user) {
      router.replace("/login");
    }
  }, [isLoading, router, user]);

  if (isLoading) {
    return <LoadingState label="Verifying session..." />;
  }
  if (!user) {
    return <LoadingState label="Redirecting to sign in..." />;
  }
  return <>{children}</>;
}

function getErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  return fallback;
}

export function LoginPanel() {
  const router = useRouter();
  const { user, isLoading, setUser } = useAuth();
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isLoading && user) {
      router.replace("/account");
    }
  }, [isLoading, router, user]);

  async function handleSubmit(input: LoginInput) {
    setIsSubmitting(true);
    setError(null);
    try {
      const signedIn = await loginUser(input);
      setUser(signedIn);
      notify.success("Signed in");
      router.push("/account");
    } catch (err) {
      setError(getErrorMessage(err, "Unable to sign in."));
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <div className="flex justify-center pt-4">
      <LoginForm
        onSubmit={handleSubmit}
        isSubmitting={isSubmitting}
        error={error}
      />
    </div>
  );
}

export function RegisterPanel() {
  const router = useRouter();
  const { user, isLoading, setUser } = useAuth();
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!isLoading && user) {
      router.replace("/account");
    }
  }, [isLoading, router, user]);

  async function handleSubmit(input: RegisterInput) {
    setIsSubmitting(true);
    setError(null);
    try {
      const created = await registerUser(input);
      setUser(created);
      notify.success("Account created");
      router.push("/account");
    } catch (err) {
      setError(getErrorMessage(err, "Unable to create account."));
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <div className="flex justify-center pt-4">
      <RegisterForm
        onSubmit={handleSubmit}
        isSubmitting={isSubmitting}
        error={error}
      />
    </div>
  );
}

export function AccountPanel() {
  const router = useRouter();
  const { user, setUser } = useAuth();
  const [isUpdatingProfile, setIsUpdatingProfile] = useState(false);
  const [isChangingPassword, setIsChangingPassword] = useState(false);
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const [profileError, setProfileError] = useState<string | null>(null);
  const [passwordError, setPasswordError] = useState<string | null>(null);

  if (!user) {
    return null;
  }

  async function handleUpdateProfile(input: UpdateProfileInput) {
    setIsUpdatingProfile(true);
    setProfileError(null);
    try {
      const updated = await updateProfile(input);
      setUser(updated);
      notify.success("Profile updated");
    } catch (err) {
      setProfileError(getErrorMessage(err, "Unable to update profile."));
    } finally {
      setIsUpdatingProfile(false);
    }
  }

  async function handleChangePassword(input: ChangePasswordInput) {
    setIsChangingPassword(true);
    setPasswordError(null);
    try {
      await changePassword(input);
      notify.success("Password updated");
    } catch (err) {
      setPasswordError(getErrorMessage(err, "Unable to change password."));
    } finally {
      setIsChangingPassword(false);
    }
  }

  async function handleLogout() {
    setIsLoggingOut(true);
    try {
      await logoutUser();
      setUser(null);
      notify.info("Signed out");
      router.replace("/login");
    } finally {
      setIsLoggingOut(false);
    }
  }

  return (
    <AccountSettings
      user={user}
      onUpdateProfile={handleUpdateProfile}
      onChangePassword={handleChangePassword}
      onLogout={handleLogout}
      isUpdatingProfile={isUpdatingProfile}
      isChangingPassword={isChangingPassword}
      isLoggingOut={isLoggingOut}
      profileError={profileError}
      passwordError={passwordError}
    />
  );
}

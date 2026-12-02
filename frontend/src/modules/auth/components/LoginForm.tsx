"use client";

import {
  Alert,
  Button,
  Card,
  FieldError,
  Form,
  Input,
  Label,
  TextField,
} from "@heroui/react";
import Link from "next/link";
import { type FormEvent, useState } from "react";
import { loginSchema } from "../schema";
import type { LoginInput } from "../types";

export interface LoginFormProps {
  onSubmit: (input: LoginInput) => Promise<void>;
  isSubmitting: boolean;
  error: string | null;
}

export function LoginForm({ onSubmit, isSubmitting, error }: LoginFormProps) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const parsed = loginSchema.safeParse({ email, password });
    if (!parsed.success) {
      const next: Record<string, string> = {};
      for (const issue of parsed.error.issues) {
        const key = String(issue.path[0] ?? "");
        if (key && !next[key]) {
          next[key] = issue.message;
        }
      }
      setFieldErrors(next);
      return;
    }

    setFieldErrors({});
    await onSubmit(parsed.data);
  }

  return (
    <Card className="w-full max-w-md border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">Sign in</h2>
        <Card.Description>
          Access your MiniCRM account using your credentials.
        </Card.Description>
      </Card.Header>

      <Card.Content>
        <Form onSubmit={handleSubmit} className="space-y-4">
          {error ? (
            <Alert status="danger">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{error}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          <TextField
            name="email"
            value={email}
            onChange={setEmail}
            isRequired
            isDisabled={isSubmitting}
            isInvalid={Boolean(fieldErrors.email)}
          >
            <Label>Email</Label>
            <Input
              type="email"
              placeholder="you@company.com"
              autoComplete="email"
            />
            {fieldErrors.email ? (
              <FieldError>{fieldErrors.email}</FieldError>
            ) : null}
          </TextField>

          <TextField
            name="password"
            value={password}
            onChange={setPassword}
            isRequired
            isDisabled={isSubmitting}
            isInvalid={Boolean(fieldErrors.password)}
          >
            <Label>Password</Label>
            <Input
              type="password"
              placeholder="••••••••"
              autoComplete="current-password"
            />
            {fieldErrors.password ? (
              <FieldError>{fieldErrors.password}</FieldError>
            ) : null}
          </TextField>

          <Button type="submit" isDisabled={isSubmitting} className="w-full">
            {isSubmitting ? "Signing in..." : "Sign in"}
          </Button>
        </Form>
      </Card.Content>

      <Card.Footer className="justify-center text-sm text-[var(--crm-ink-muted)]">
        <span>
          New to MiniCRM?{" "}
          <Link
            href="/register"
            className="font-medium text-[var(--crm-accent)] hover:underline"
          >
            Create an account
          </Link>
        </span>
      </Card.Footer>
    </Card>
  );
}

"use client";

import {
  Alert,
  Button,
  EmptyState as HeroEmptyState,
  Spinner,
} from "@heroui/react";
import type { ReactNode } from "react";

export interface LoadingStateProps {
  label?: string;
}

export function LoadingState({ label = "Loading..." }: LoadingStateProps) {
  return (
    <output
      aria-live="polite"
      className="flex items-center justify-center gap-3 rounded-[var(--crm-radius-lg)] border border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-sm text-[var(--crm-ink-muted)] shadow-[var(--crm-shadow-sm)]"
    >
      <Spinner size="sm" aria-hidden="true" />
      <span>{label}</span>
    </output>
  );
}

export interface EmptyStateProps {
  title: string;
  description?: string;
  action?: ReactNode;
}

export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <HeroEmptyState className="flex flex-col items-center justify-center gap-3 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
      <div className="space-y-1">
        <p className="text-base font-semibold text-[var(--crm-ink)]">{title}</p>
        {description ? (
          <p className="text-sm text-[var(--crm-ink-muted)]">{description}</p>
        ) : null}
      </div>
      {action ? <div className="pt-1">{action}</div> : null}
    </HeroEmptyState>
  );
}

export interface ErrorStateProps {
  title?: string;
  message: string;
  onRetry?: () => void;
  retryLabel?: string;
}

export function ErrorState({
  title = "Something went wrong",
  message,
  onRetry,
  retryLabel = "Try again",
}: ErrorStateProps) {
  return (
    <Alert status="danger" className="items-start justify-between gap-4">
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Title>{title}</Alert.Title>
        <Alert.Description>{message}</Alert.Description>
      </Alert.Content>
      {onRetry ? (
        <Button size="sm" variant="secondary" onPress={onRetry}>
          {retryLabel}
        </Button>
      ) : null}
    </Alert>
  );
}

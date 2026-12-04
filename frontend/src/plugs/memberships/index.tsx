"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState, notify } from "@/core/ui";
import {
  AddMemberForm,
  type AddMemberInput,
  type Member,
  MemberList,
  type Role,
} from "@/modules/memberships";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { addMember, removeMember, updateMemberRole } from "./commands";
import { fetchMembers } from "./queries";

export interface MembershipsPanelProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: Role;
  } | null;
  currentUserId: string;
}

export function MembershipsPanel({
  activeWorkspace,
  currentUserId,
}: MembershipsPanelProps) {
  const [members, setMembers] = useState<Member[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isAdding, setIsAdding] = useState(false);
  const [addError, setAddError] = useState<string | null>(null);
  const [busyUserId, setBusyUserId] = useState<string | null>(null);

  const canViewMembers =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const isAdmin = activeWorkspace?.role === "ADMIN";
  const workspaceId = activeWorkspace?.id ?? null;

  const loadMembers = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId || !canViewMembers) {
        setMembers([]);
        setLoadError(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setLoadError(null);
      try {
        const list = await fetchMembers(signal);
        if (!signal?.aborted) {
          setMembers(list);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setLoadError(
          err instanceof ApiError
            ? err.message
            : "Unable to load workspace members.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [workspaceId, canViewMembers],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadMembers(controller.signal);
    return () => controller.abort();
  }, [loadMembers]);

  async function handleAddMember(input: AddMemberInput) {
    setIsAdding(true);
    setAddError(null);
    try {
      const created = await addMember(input);
      setMembers((prev) => [...prev, created]);
      notify.success(`${created.name} added as ${created.role}`);
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to add member.";
      setAddError(message);
      throw err;
    } finally {
      setIsAdding(false);
    }
  }

  async function handleChangeRole(userId: string, role: Role) {
    setBusyUserId(userId);
    try {
      const updated = await updateMemberRole(userId, { role });
      setMembers((prev) =>
        prev.map((item) => (item.userId === userId ? updated : item)),
      );
      notify.success(`${updated.name} is now ${updated.role}`);
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to update member role.";
      notify.danger("Role update failed", { description: message });
    } finally {
      setBusyUserId(null);
    }
  }

  async function handleRemoveMember(userId: string) {
    setBusyUserId(userId);
    try {
      await removeMember(userId);
      setMembers((prev) => prev.filter((item) => item.userId !== userId));
      notify.success("Member removed");
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to remove member.";
      notify.danger("Member removal failed", { description: message });
    } finally {
      setBusyUserId(null);
    }
  }

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to manage its members."
        action={
          <Link href="/workspaces">
            <Button size="sm">Choose workspace</Button>
          </Link>
        }
      />
    );
  }

  if (!canViewMembers) {
    return (
      <Alert status="accent">
        <Alert.Content>
          <Alert.Title>Restricted access</Alert.Title>
          <Alert.Description>
            Your role ({activeWorkspace.role}) in {activeWorkspace.name} does
            not include permission to view or manage workspace members.
          </Alert.Description>
        </Alert.Content>
      </Alert>
    );
  }

  if (isLoading) {
    return <LoadingState label="Loading workspace members..." />;
  }

  if (loadError) {
    return (
      <ErrorState
        title="Members unavailable"
        message={loadError}
        onRetry={() => {
          void loadMembers();
        }}
      />
    );
  }

  return (
    <div className="space-y-6">
      {isAdmin ? (
        <AddMemberForm
          onSubmit={handleAddMember}
          isSubmitting={isAdding}
          error={addError}
        />
      ) : (
        <Alert status="accent">
          <Alert.Content>
            <Alert.Description>
              You have MANAGER access in {activeWorkspace.name}. You can view
              the member directory, while only ADMIN users can add or update
              members.
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      <section aria-label="Workspace members directory" className="space-y-3">
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          Members ({members.length})
        </h2>
        <MemberList
          members={members}
          currentUserId={currentUserId}
          isAdmin={isAdmin}
          busyUserId={busyUserId}
          onChangeRole={handleChangeRole}
          onRemove={handleRemoveMember}
        />
      </section>
    </div>
  );
}

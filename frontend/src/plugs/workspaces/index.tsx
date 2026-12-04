"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState, notify } from "@/core/ui";
import {
  CreateWorkspaceForm,
  type CreateWorkspaceInput,
  type UpdateWorkspaceInput,
  type Workspace,
  WorkspaceList,
  WorkspaceSettingsForm,
  WorkspaceSwitcher,
} from "@/modules/workspaces";
import { Button } from "@heroui/react";
import Link from "next/link";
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
  createWorkspace,
  switchWorkspace,
  updateCurrentWorkspace,
} from "./commands";
import { fetchCurrentWorkspace, fetchWorkspaces } from "./queries";

interface WorkspaceContextValue {
  workspaces: Workspace[];
  activeWorkspace: Workspace | null;
  isLoading: boolean;
  isSwitching: boolean;
  error: string | null;
  refresh: () => Promise<void>;
  selectWorkspace: (tenantId: string) => Promise<void>;
  addWorkspace: (input: CreateWorkspaceInput) => Promise<Workspace>;
  updateActiveWorkspace: (input: UpdateWorkspaceInput) => Promise<Workspace>;
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

export function WorkspaceProvider({
  children,
  isAuthenticated,
}: {
  children: ReactNode;
  isAuthenticated: boolean;
}) {
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [activeWorkspace, setActiveWorkspace] = useState<Workspace | null>(
    null,
  );
  const [isLoading, setIsLoading] = useState(false);
  const [isSwitching, setIsSwitching] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    if (!isAuthenticated) {
      setWorkspaces([]);
      setActiveWorkspace(null);
      setError(null);
      setIsLoading(false);
      return;
    }

    setIsLoading(true);
    setError(null);
    try {
      const [list, current] = await Promise.all([
        fetchWorkspaces(),
        fetchCurrentWorkspace(),
      ]);
      setWorkspaces(list);
      setActiveWorkspace(current);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : "Unable to load workspaces.",
      );
    } finally {
      setIsLoading(false);
    }
  }, [isAuthenticated]);

  useEffect(() => {
    if (!isAuthenticated) {
      setWorkspaces([]);
      setActiveWorkspace(null);
      setError(null);
      setIsLoading(false);
      return;
    }

    const controller = new AbortController();
    setIsLoading(true);
    setError(null);

    Promise.all([
      fetchWorkspaces(controller.signal),
      fetchCurrentWorkspace(controller.signal),
    ])
      .then(([list, current]) => {
        setWorkspaces(list);
        setActiveWorkspace(current);
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") {
          return;
        }
        setError(
          err instanceof ApiError ? err.message : "Unable to load workspaces.",
        );
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setIsLoading(false);
        }
      });

    return () => {
      controller.abort();
    };
  }, [isAuthenticated]);

  const selectWorkspace = useCallback(async (tenantId: string) => {
    setIsSwitching(true);
    try {
      const selected = await switchWorkspace(tenantId);
      setActiveWorkspace(selected);
      setWorkspaces((prev) =>
        prev.map((w) => (w.id === selected.id ? selected : w)),
      );
      notify.success(`Switched to ${selected.name}`);
    } finally {
      setIsSwitching(false);
    }
  }, []);

  const addWorkspace = useCallback(async (input: CreateWorkspaceInput) => {
    const created = await createWorkspace(input);
    setWorkspaces((prev) => [...prev, created]);
    setActiveWorkspace(created);
    notify.success(`Created ${created.name}`);
    return created;
  }, []);

  const updateActiveWorkspace = useCallback(
    async (input: UpdateWorkspaceInput) => {
      const updated = await updateCurrentWorkspace(input);
      setActiveWorkspace(updated);
      setWorkspaces((prev) =>
        prev.map((w) => (w.id === updated.id ? updated : w)),
      );
      notify.success("Workspace settings updated");
      return updated;
    },
    [],
  );

  const value = useMemo(
    () => ({
      workspaces,
      activeWorkspace,
      isLoading,
      isSwitching,
      error,
      refresh,
      selectWorkspace,
      addWorkspace,
      updateActiveWorkspace,
    }),
    [
      workspaces,
      activeWorkspace,
      isLoading,
      isSwitching,
      error,
      refresh,
      selectWorkspace,
      addWorkspace,
      updateActiveWorkspace,
    ],
  );

  return (
    <WorkspaceContext.Provider value={value}>
      {children}
    </WorkspaceContext.Provider>
  );
}

export function useWorkspaces(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error("useWorkspaces must be used within a WorkspaceProvider");
  }
  return ctx;
}

export function WorkspaceHeaderSwitcher() {
  const { workspaces, activeWorkspace, selectWorkspace, isSwitching } =
    useWorkspaces();

  return (
    <WorkspaceSwitcher
      workspaces={workspaces}
      activeWorkspaceId={activeWorkspace?.id ?? null}
      onSelect={selectWorkspace}
      isSwitching={isSwitching}
    />
  );
}

export function WorkspacesPanel() {
  const {
    workspaces,
    activeWorkspace,
    isLoading,
    isSwitching,
    error,
    refresh,
    selectWorkspace,
    addWorkspace,
  } = useWorkspaces();

  const [isCreating, setIsCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);

  async function handleCreate(input: CreateWorkspaceInput) {
    setIsCreating(true);
    setCreateError(null);
    try {
      await addWorkspace(input);
    } catch (err) {
      setCreateError(
        err instanceof ApiError ? err.message : "Unable to create workspace.",
      );
    } finally {
      setIsCreating(false);
    }
  }

  return (
    <div className="grid gap-6 lg:grid-cols-3">
      <div className="lg:col-span-2">
        {isLoading ? (
          <LoadingState label="Loading workspaces..." />
        ) : error ? (
          <ErrorState
            message={error}
            onRetry={() => {
              void refresh();
            }}
          />
        ) : (
          <WorkspaceList
            workspaces={workspaces}
            activeWorkspaceId={activeWorkspace?.id ?? null}
            onSelect={selectWorkspace}
            isSwitching={isSwitching}
          />
        )}
      </div>

      <div>
        <CreateWorkspaceForm
          onSubmit={handleCreate}
          isSubmitting={isCreating}
          error={createError}
        />
      </div>
    </div>
  );
}

export function WorkspaceSettingsPanel() {
  const { activeWorkspace, isLoading, updateActiveWorkspace } = useWorkspaces();
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (isLoading) {
    return <LoadingState label="Loading workspace settings..." />;
  }

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace"
        description="Select or create a workspace before managing settings."
        action={
          <Link href="/workspaces">
            <Button size="sm">Manage workspaces</Button>
          </Link>
        }
      />
    );
  }

  async function handleSubmit(input: UpdateWorkspaceInput) {
    setIsSubmitting(true);
    setError(null);
    try {
      await updateActiveWorkspace(input);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "Unable to update workspace settings.",
      );
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <WorkspaceSettingsForm
      workspace={activeWorkspace}
      onSubmit={handleSubmit}
      isSubmitting={isSubmitting}
      error={error}
    />
  );
}

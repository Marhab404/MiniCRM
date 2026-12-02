"use client";

import { ListBox, Select } from "@heroui/react";
import type { Workspace } from "../types";

export interface WorkspaceSwitcherProps {
  workspaces: ReadonlyArray<Workspace>;
  activeWorkspaceId: string | null;
  onSelect: (tenantId: string) => Promise<void>;
  isSwitching: boolean;
}

export function WorkspaceSwitcher({
  workspaces,
  activeWorkspaceId,
  onSelect,
  isSwitching,
}: WorkspaceSwitcherProps) {
  if (workspaces.length === 0) {
    return null;
  }

  return (
    <Select
      aria-label="Active workspace"
      placeholder="Select workspace"
      value={activeWorkspaceId ?? undefined}
      onChange={(key) => {
        if (typeof key === "string" && key !== activeWorkspaceId) {
          void onSelect(key);
        }
      }}
      isDisabled={isSwitching}
      className="w-44"
    >
      <Select.Trigger>
        <Select.Value />
        <Select.Indicator />
      </Select.Trigger>
      <Select.Popover>
        <ListBox>
          {workspaces.map((ws) => (
            <ListBox.Item key={ws.id} id={ws.id} textValue={ws.name}>
              {ws.name}
            </ListBox.Item>
          ))}
        </ListBox>
      </Select.Popover>
    </Select>
  );
}

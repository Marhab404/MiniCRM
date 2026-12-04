"use client";

import {
  AlertDialog,
  Button,
  Card,
  Chip,
  EmptyState,
  ListBox,
  Select,
} from "@heroui/react";
import { useState } from "react";
import type { Member, Role } from "../types";

export interface MemberListProps {
  members: ReadonlyArray<Member>;
  currentUserId: string;
  isAdmin: boolean;
  busyUserId: string | null;
  onChangeRole: (userId: string, role: Role) => Promise<void>;
  onRemove: (userId: string) => Promise<void>;
}

const ROLE_OPTIONS: ReadonlyArray<{ id: Role; label: string }> = [
  { id: "ADMIN", label: "ADMIN" },
  { id: "MANAGER", label: "MANAGER" },
  { id: "MEMBER", label: "MEMBER" },
];

export function MemberList({
  members,
  currentUserId,
  isAdmin,
  busyUserId,
  onChangeRole,
  onRemove,
}: MemberListProps) {
  const [confirmTarget, setConfirmTarget] = useState<Member | null>(null);

  if (members.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No workspace members found
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          Add an existing user to collaborate in this workspace.
        </p>
      </EmptyState>
    );
  }

  const adminCount = members.filter((m) => m.role === "ADMIN").length;

  return (
    <>
      <div className="space-y-3">
        {members.map((member) => {
          const isSelf = member.userId === currentUserId;
          const isLastAdmin = member.role === "ADMIN" && adminCount <= 1;
          const isBusy = busyUserId === member.userId;

          return (
            <Card
              key={member.userId}
              className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]"
            >
              <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-base font-semibold text-[var(--crm-ink)]">
                      {member.name}
                    </h2>
                    <Chip size="sm" variant="soft">
                      <Chip.Label>{member.role}</Chip.Label>
                    </Chip>
                    {isSelf ? (
                      <Chip size="sm" color="accent" variant="soft">
                        <Chip.Label>You</Chip.Label>
                      </Chip>
                    ) : null}
                  </div>
                  <p className="text-xs text-[var(--crm-ink-muted)]">
                    {member.email}
                  </p>
                </div>

                {isAdmin ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <Select
                      aria-label={`Role for ${member.name}`}
                      value={member.role}
                      onChange={(key) => {
                        if (typeof key === "string" && key !== member.role) {
                          void onChangeRole(member.userId, key as Role);
                        }
                      }}
                      isDisabled={isBusy || isLastAdmin}
                      className="w-36"
                    >
                      <Select.Trigger>
                        <Select.Value />
                        <Select.Indicator />
                      </Select.Trigger>
                      <Select.Popover>
                        <ListBox>
                          {ROLE_OPTIONS.map((opt) => (
                            <ListBox.Item
                              key={opt.id}
                              id={opt.id}
                              textValue={opt.label}
                            >
                              {opt.label}
                            </ListBox.Item>
                          ))}
                        </ListBox>
                      </Select.Popover>
                    </Select>

                    <Button
                      size="sm"
                      variant="danger"
                      aria-label={`Remove ${member.name}`}
                      isDisabled={isBusy || isLastAdmin}
                      onPress={() => {
                        setConfirmTarget(member);
                      }}
                    >
                      Remove
                    </Button>
                  </div>
                ) : null}
              </Card.Header>
            </Card>
          );
        })}
      </div>

      <AlertDialog
        isOpen={confirmTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setConfirmTarget(null);
          }
        }}
      >
        <AlertDialog.Backdrop>
          <AlertDialog.Container>
            <AlertDialog.Dialog>
              <AlertDialog.Header>
                <AlertDialog.Heading>Remove member</AlertDialog.Heading>
              </AlertDialog.Header>
              <AlertDialog.Body>
                <p className="text-sm text-[var(--crm-ink-muted)]">
                  {confirmTarget
                    ? `Remove ${confirmTarget.name} (${confirmTarget.email}) from this workspace?`
                    : ""}
                </p>
              </AlertDialog.Body>
              <AlertDialog.Footer>
                <Button
                  variant="secondary"
                  onPress={() => {
                    setConfirmTarget(null);
                  }}
                >
                  Cancel
                </Button>
                <Button
                  variant="danger"
                  onPress={() => {
                    if (confirmTarget) {
                      void onRemove(confirmTarget.userId);
                    }
                    setConfirmTarget(null);
                  }}
                >
                  Confirm removal
                </Button>
              </AlertDialog.Footer>
            </AlertDialog.Dialog>
          </AlertDialog.Container>
        </AlertDialog.Backdrop>
      </AlertDialog>
    </>
  );
}

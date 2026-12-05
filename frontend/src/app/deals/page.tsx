"use client";

import { httpGet } from "@/core/http";
import { LoadingState, PageHeader } from "@/core/ui";
import type { SelectOption } from "@/modules/deals";
import { ProtectedRoute } from "@/plugs/auth";
import { fetchCompanies } from "@/plugs/companies/queries";
import { fetchContacts } from "@/plugs/contacts/queries";
import { DealsPanel } from "@/plugs/deals";
import { useWorkspaces } from "@/plugs/workspaces";
import { useEffect, useState } from "react";

interface MemberListResponse {
  members: Array<{
    userId: string;
    name: string;
    email: string;
    role: string;
  }>;
}

function DealsContent() {
  const { activeWorkspace, isLoading } = useWorkspaces();
  const [companyOptions, setCompanyOptions] = useState<SelectOption[]>([]);
  const [contactOptions, setContactOptions] = useState<SelectOption[]>([]);
  const [memberOptions, setMemberOptions] = useState<SelectOption[]>([]);
  const workspaceId = activeWorkspace?.id ?? null;
  const workspaceRole = activeWorkspace?.role ?? "";
  const canReadMembers =
    workspaceRole === "ADMIN" || workspaceRole === "MANAGER";

  useEffect(() => {
    if (!workspaceId) {
      setCompanyOptions([]);
      setContactOptions([]);
      setMemberOptions([]);
      return;
    }

    const controller = new AbortController();

    fetchCompanies(
      {
        q: "",
        industry: "",
        sortBy: "name",
        sortDir: "asc",
        page: 1,
        pageSize: 100,
      },
      controller.signal,
    )
      .then((res) => {
        if (!controller.signal.aborted) {
          setCompanyOptions(
            res.companies.map((c) => ({ id: c.id, label: c.name })),
          );
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setCompanyOptions([]);
        }
      });

    fetchContacts(
      {
        q: "",
        companyId: "",
        sortBy: "name",
        sortDir: "asc",
        page: 1,
        pageSize: 100,
      },
      controller.signal,
    )
      .then((res) => {
        if (!controller.signal.aborted) {
          setContactOptions(
            res.contacts.map((c) => ({
              id: c.id,
              label: `${c.firstName} ${c.lastName}`,
            })),
          );
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setContactOptions([]);
        }
      });

    if (canReadMembers) {
      httpGet<MemberListResponse>("/api/v1/workspaces/current/members", {
        signal: controller.signal,
      })
        .then((res) => {
          if (!controller.signal.aborted) {
            setMemberOptions(
              res.members.map((m) => ({
                id: m.userId,
                label: `${m.name} (${m.role})`,
              })),
            );
          }
        })
        .catch(() => {
          if (!controller.signal.aborted) {
            setMemberOptions([]);
          }
        });
    } else {
      setMemberOptions([]);
    }

    return () => controller.abort();
  }, [workspaceId, canReadMembers]);

  if (isLoading && !activeWorkspace) {
    return <LoadingState label="Loading workspace..." />;
  }

  return (
    <DealsPanel
      key={workspaceId ?? "none"}
      activeWorkspace={activeWorkspace}
      companyOptions={companyOptions}
      contactOptions={contactOptions}
      memberOptions={memberOptions}
    />
  );
}

export default function DealsPage() {
  return (
    <ProtectedRoute>
      <PageHeader
        title="Deals & Pipeline"
        description="Track sales opportunities, move deals through pipeline stages, and monitor conversion KPIs."
      />
      <DealsContent />
    </ProtectedRoute>
  );
}

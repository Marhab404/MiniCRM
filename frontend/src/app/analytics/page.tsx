"use client";

import { LoadingState, PageHeader } from "@/core/ui";
import { AnalyticsDashboard } from "@/plugs/analytics";
import { ProtectedRoute } from "@/plugs/auth";
import { useWorkspaces } from "@/plugs/workspaces";

export default function AnalyticsPage() {
  const { activeWorkspace, isLoading } = useWorkspaces();

  return (
    <ProtectedRoute>
      <div className="space-y-6">
        <PageHeader
          title="Analytics"
          description="PostgreSQL-backed activity KPIs, windowed Spark aggregations, and GraphFrames / GraphX access insights."
        />

        {isLoading ? (
          <LoadingState label="Loading workspace context..." />
        ) : (
          <AnalyticsDashboard activeWorkspace={activeWorkspace} />
        )}
      </div>
    </ProtectedRoute>
  );
}

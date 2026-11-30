"use client";

import { ApiError } from "@/core/errors";
import { type HealthReport, HealthStatus } from "@/modules/health";
import { useCallback, useEffect, useRef, useState } from "react";
import { fetchHealth } from "./queries";

export function HealthStatusPanel() {
  const [report, setReport] = useState<HealthReport | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  const loadHealth = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setIsLoading(true);
    setError(null);

    try {
      const data = await fetchHealth(controller.signal);
      setReport(data);
    } catch (err) {
      if (err instanceof DOMException && err.name === "AbortError") {
        return;
      }
      setReport(null);
      setError(
        err instanceof ApiError
          ? err.message
          : "Unable to verify backend health.",
      );
    } finally {
      if (abortRef.current === controller) {
        setIsLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    void loadHealth();
    return () => {
      abortRef.current?.abort();
    };
  }, [loadHealth]);

  return (
    <HealthStatus
      report={report}
      isLoading={isLoading}
      error={error}
      onRefresh={() => {
        void loadHealth();
      }}
    />
  );
}

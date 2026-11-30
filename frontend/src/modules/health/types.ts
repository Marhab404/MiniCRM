export interface HealthReport {
  status: "ok";
  service: string;
  environment: string;
  timestamp: string;
}

export interface HealthStatusProps {
  report: HealthReport | null;
  isLoading: boolean;
  error: string | null;
  onRefresh: () => void;
}

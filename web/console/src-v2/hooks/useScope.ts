import { useSearchParams } from "react-router-dom";

export const V2_TIME_RANGES = ["1h", "24h", "7d", "30d"] as const;
export type V2TimeRange = (typeof V2_TIME_RANGES)[number];

export function useV2Scope() {
  const [params, setParams] = useSearchParams();
  const project = params.get("project") ?? "all";
  const time = (V2_TIME_RANGES as readonly string[]).includes(
    params.get("time") ?? "",
  )
    ? (params.get("time") as V2TimeRange)
    : "24h";
  const tenant = params.get("tenant") ?? "";

  const update = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (
      value === "" ||
      value === "all" ||
      (key === "time" && value === "24h")
    ) {
      next.delete(key);
    } else {
      next.set(key, value);
    }
    setParams(next, { replace: true });
  };

  return {
    tenant,
    project,
    time,
    setTenant: (value: string) => update("tenant", value),
    setProject: (value: string) => update("project", value),
    setTime: (value: string) => update("time", value),
  };
}

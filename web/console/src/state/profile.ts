import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";

export type ProfileView = {
  profile: string;
  capabilities: string[];
};

export function useProfile() {
  return useQuery({
    queryKey: ["profile"],
    queryFn: () => api<ProfileView>("/api/admin/profile"),
    staleTime: Infinity,
  });
}

export function useCapability(capability: string): boolean {
  const { data } = useProfile();
  return data?.capabilities.includes(capability) ?? false;
}

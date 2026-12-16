import { createContext, useContext, type ReactNode } from "react";

type ProfileValue = {
  profile: string;
  capabilities: string[];
};

const ProfileContext = createContext<ProfileValue>({
  profile: "lite",
  capabilities: [],
});

export function ProfileProvider({
  profile,
  capabilities,
  children,
}: ProfileValue & { children: ReactNode }) {
  return (
    <ProfileContext.Provider value={{ profile, capabilities }}>
      {children}
    </ProfileContext.Provider>
  );
}

export function useProfile() {
  return useContext(ProfileContext);
}

export function CapabilityGate({
  capability,
  children,
  fallback = null,
}: {
  capability: string;
  children: ReactNode;
  fallback?: ReactNode;
}) {
  const { capabilities } = useProfile();
  return capabilities.includes(capability) ? children : fallback;
}

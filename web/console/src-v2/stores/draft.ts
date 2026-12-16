import { create } from "zustand";

type DraftState = {
  changed: number;
  label: string;
  setChanged: (changed: number, label?: string) => void;
  clear: () => void;
};

export const useDraftStore = create<DraftState>((set) => ({
  changed: 0,
  label: "",
  setChanged: (changed, label = "") => set({ changed, label }),
  clear: () => set({ changed: 0, label: "" }),
}));

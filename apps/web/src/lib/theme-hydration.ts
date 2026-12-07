import { useSyncExternalStore } from "react";

const subscribe = () => () => {};
const getClientSnapshot = () => true;
const getServerSnapshot = () => false;

export function useHydrated(): boolean {
  return useSyncExternalStore(subscribe, getClientSnapshot, getServerSnapshot);
}

export function shouldShowSunIcon(
  mounted: boolean,
  resolvedTheme: string | undefined,
): boolean {
  return mounted && resolvedTheme === "dark";
}

import { expect, test } from "vitest";
import { visibleNavigation } from "./navigation";

test("V2 navigation follows profile capability boundaries", () => {
  const lite = visibleNavigation("lite");
  const enterprise = visibleNavigation("enterprise");
  expect(lite.some((group) => group.platform)).toBe(false);
  expect(
    lite
      .flatMap((group) => group.items)
      .some((item) => item.key === "compliance"),
  ).toBe(false);
  expect(enterprise.some((group) => group.platform)).toBe(true);
  expect(
    enterprise
      .flatMap((group) => group.items)
      .some((item) => item.key === "compliance"),
  ).toBe(true);
  const tenantAdmin = visibleNavigation("enterprise", "tenant_admin");
  const systemAdmin = visibleNavigation("enterprise", "system_admin");
  expect(
    tenantAdmin
      .flatMap((group) => group.items)
      .some((item) => item.key === "system-config"),
  ).toBe(false);
  expect(
    systemAdmin
      .flatMap((group) => group.items)
      .some((item) => item.key === "system-config"),
  ).toBe(true);
});

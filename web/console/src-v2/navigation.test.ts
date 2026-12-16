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
});

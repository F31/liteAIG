import { render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { DraftBar } from "./DraftBar";

test("DraftBar stays hidden with no changes", () => {
  const { container } = render(
    <DraftBar
      count={0}
      label="draft"
      onReview={vi.fn()}
      onDiscard={vi.fn()}
      onPublish={vi.fn()}
    />,
  );
  expect(container).toBeEmptyDOMElement();
});

test("DraftBar surfaces review, discard and publish actions", () => {
  render(
    <DraftBar
      count={3}
      label="Pricing changes"
      onReview={vi.fn()}
      onDiscard={vi.fn()}
      onPublish={vi.fn()}
    />,
  );
  expect(screen.getByText("Pricing changes")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Review" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Publish" })).toBeInTheDocument();
});

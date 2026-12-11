import * as React from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { HvSegmented, HvTabPanel } from "@/components/hv";

type Tab = "lessons" | "exercises";

const OPTIONS = [
  { value: "lessons", label: "Buổi học" },
  { value: "exercises", label: "Bài tập" },
] as const satisfies readonly { value: Tab; label: string }[];

function Harness() {
  const [tab, setTab] = React.useState<Tab>("lessons");
  return (
    <>
      <HvSegmented<Tab>
        variant="tabs"
        idBase="program"
        aria-label="Nội dung"
        options={OPTIONS}
        value={tab}
        onValueChange={setTab}
      />
      <HvTabPanel idBase="program" value={tab} className="mt-3">
        {tab === "lessons" ? "Danh sách buổi" : "Danh sách bài tập"}
      </HvTabPanel>
    </>
  );
}

describe("HvTabPanel", () => {
  it("is the panel the selected tab controls and is named by that tab", async () => {
    const user = userEvent.setup();
    render(<Harness />);

    const panel = screen.getByRole("tabpanel", { name: "Buổi học" });
    expect(panel).toHaveTextContent("Danh sách buổi");
    expect(panel).toHaveClass("mt-3");
    expect(screen.getByRole("tab", { name: "Buổi học", selected: true })).toHaveAttribute(
      "aria-controls",
      panel.id,
    );

    await user.click(screen.getByRole("tab", { name: "Bài tập" }));

    const next = screen.getByRole("tabpanel", { name: "Bài tập" });
    expect(next).toHaveTextContent("Danh sách bài tập");
    expect(screen.getByRole("tab", { name: "Bài tập", selected: true })).toHaveAttribute(
      "aria-controls",
      next.id,
    );
  });
});

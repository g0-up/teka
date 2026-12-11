import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ImportReportSummary } from "../components/import-report-summary";
import type { ImportReport } from "../schemas/import-schemas";

const ZERO = { created: 0, reused: 0 };

function report(overrides: Partial<ImportReport> = {}): ImportReport {
  return {
    committed: false,
    classes: ZERO,
    schedules: ZERO,
    contacts: ZERO,
    students: ZERO,
    enrollments: ZERO,
    contacts_without_phone: 0,
    placeholders: [],
    ...overrides,
  };
}

describe("ImportReportSummary", () => {
  it("shows the success header once a commit created rows", () => {
    render(
      <ImportReportSummary
        report={report({ committed: true, classes: { created: 2, reused: 0 } })}
      />,
    );
    expect(screen.getByText("Đã nhập xong")).toBeInTheDocument();
  });

  it("shows the valid-file header for a check that reuses existing rows", () => {
    // A re-import touches nothing new but still has data rows: reused counts
    // keep it out of the empty-file branch.
    render(<ImportReportSummary report={report({ classes: { created: 0, reused: 2 } })} />);
    expect(screen.getByText("File hợp lệ")).toBeInTheDocument();
  });

  it("lists the teacher phones registered as accounts awaiting activation", () => {
    render(
      <ImportReportSummary
        report={report({
          committed: true,
          classes: { created: 1, reused: 0 },
          placeholders: ["+84900000101"],
        })}
      />,
    );
    expect(screen.getByText("Đã tạo 1 giáo viên chưa kích hoạt")).toBeInTheDocument();
    expect(screen.getByText("0900000101")).toBeInTheDocument();
    expect(
      screen.getByText(/mời các số này ở thẻ mời giáo viên trong cài đặt trung tâm/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/mở kỳ học phí tháng này/i)).toBeInTheDocument();
  });

  it("counts the parents a check would create without a phone", () => {
    render(
      <ImportReportSummary
        report={report({ contacts: { created: 3, reused: 0 }, contacts_without_phone: 2 })}
      />,
    );
    expect(screen.getByText("2 phụ huynh sẽ được tạo chưa có số điện thoại")).toBeInTheDocument();
  });

  it("shows no phone notice when every parent row had a phone", () => {
    render(<ImportReportSummary report={report({ contacts: { created: 1, reused: 0 } })} />);
    expect(screen.queryByText(/chưa có số điện thoại/i)).not.toBeInTheDocument();
  });

  it("shows no activation notice when every teacher already has an account", () => {
    render(<ImportReportSummary report={report({ classes: { created: 1, reused: 0 } })} />);
    expect(screen.queryByText(/chưa kích hoạt/i)).not.toBeInTheDocument();
  });

  it("warns instead of vouching for an all-zero report", () => {
    render(<ImportReportSummary report={report({ committed: true })} />);
    expect(screen.queryByText("Đã nhập xong")).not.toBeInTheDocument();
    expect(screen.getByText(/không có dòng dữ liệu nào/i)).toBeInTheDocument();
  });
});

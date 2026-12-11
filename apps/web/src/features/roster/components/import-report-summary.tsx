import { HvCard } from "@/components/hv";
import { formatPhoneLocal } from "@/lib/utils/format";

import type { ImportReport, ImportReportEntity } from "../schemas/import-schemas";

/** Row order follows the order the import creates them, so the counts read top-down. */
const ENTITY_LABELS: {
  key: keyof Omit<ImportReport, "committed" | "placeholders" | "contacts_without_phone">;
  label: string;
}[] = [
  { key: "classes", label: "Lớp" },
  { key: "schedules", label: "Buổi học trong tuần" },
  { key: "contacts", label: "Phụ huynh" },
  { key: "students", label: "Học sinh" },
  { key: "enrollments", label: "Ghi danh" },
];

/**
 * Teachers named by a phone nobody had registered become accounts awaiting
 * activation: their classes import now, but they cannot sign in until the
 * owner invites the same phone from the center page. Until then their classes only
 * bill if the owner opens the period from the class page.
 */
function PlaceholderNotice({ phones, committed }: { phones: string[]; committed: boolean }) {
  return (
    <div className="mt-3 rounded-[var(--radius-lg)] bg-sun-100 p-3 text-[length:var(--text-xs)] text-ink-700">
      <p className="font-bold text-ink-900">
        {committed
          ? `Đã tạo ${phones.length} giáo viên chưa kích hoạt`
          : `Sẽ tạo ${phones.length} giáo viên chưa kích hoạt`}
      </p>
      <ul className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5">
        {phones.map((phone) => (
          <li key={phone} className="font-mono">
            {formatPhoneLocal(phone)}
          </li>
        ))}
      </ul>
      <p className="mt-1 text-ink-500">
        Mời các số này ở thẻ Mời giáo viên trong Cài đặt trung tâm để giáo viên đăng nhập.
      </p>
      <p className="mt-1 text-ink-500">
        Lớp của giáo viên chưa kích hoạt được tính học phí khi giáo viên nhận lời mời, hoặc khi chủ
        trung tâm bấm “Mở kỳ học phí tháng này” ở trang chi tiết lớp.
      </p>
    </div>
  );
}

/**
 * A blank parent phone imports as its own contact: two siblings under one
 * parent name become two parents, billed apart, until the owner adds a phone
 * and merges them by hand.
 */
function PhonelessContactsNotice({ count, committed }: { count: number; committed: boolean }) {
  return (
    <div className="mt-3 rounded-[var(--radius-lg)] bg-cream-100 p-3 text-[length:var(--text-xs)] text-ink-700">
      <p className="font-bold text-ink-900">
        {committed
          ? `${count} phụ huynh được tạo chưa có số điện thoại`
          : `${count} phụ huynh sẽ được tạo chưa có số điện thoại`}
      </p>
      <p className="mt-1 text-ink-500">
        Mỗi dòng không có SĐT phụ huynh là một phụ huynh riêng, kể cả khi trùng tên. Thêm số điện
        thoại trong mục Người liên hệ để nhắn tin cho phụ huynh; anh chị em muốn chung một phiếu học
        phí thì sửa học sinh, chọn cùng một người liên hệ.
      </p>
    </div>
  );
}

function EntityRow({ label, entity }: { label: string; entity: ImportReportEntity }) {
  return (
    <div className="flex items-center justify-between border-t border-line-100 py-2 first:border-t-0">
      <span className="text-[length:var(--text-xs)] text-ink-500">{label}</span>
      <span className="text-[length:var(--text-xs)]">
        <span className="font-extrabold text-mint-600">{entity.created}</span>
        <span className="text-ink-500"> tạo mới · </span>
        <span className="font-extrabold text-ink-900">{entity.reused}</span>
        <span className="text-ink-500"> đã có sẵn</span>
      </span>
    </div>
  );
}

/**
 * A report touches nothing when every entity is neither created nor reused —
 * the "successfully imported nothing" shape of an empty workbook. The server
 * now rejects that with a 422 before it ever becomes a report, so this can
 * only reach the UI from an old client or API drift; the check keeps the
 * success header from ever vouching for an empty file.
 */
function isEmptyReport(report: ImportReport): boolean {
  return ENTITY_LABELS.every(({ key }) => report[key].created === 0 && report[key].reused === 0);
}

/**
 * The created/reused split for one run. A re-import of an unchanged file
 * reports every entity as "đã có sẵn" with nothing created — that is the
 * operator's only evidence the second upload was a no-op rather than a
 * silent duplication, so the split is always shown, even when zero.
 */
export function ImportReportSummary({ report }: { report: ImportReport }) {
  if (isEmptyReport(report)) {
    return (
      <HvCard variant="flat" className="text-[length:var(--text-xs)] text-coral-600">
        File không có dòng dữ liệu nào — nhập từ dòng 2 trở đi, ngay dưới dòng tiêu đề.
      </HvCard>
    );
  }

  return (
    <HvCard>
      <p className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        {report.committed ? "Đã nhập xong" : "File hợp lệ"}
      </p>
      <p className="mt-0.5 text-[length:var(--text-xs)] text-ink-500">
        {report.committed
          ? "Dữ liệu đã được ghi vào hệ thống."
          : "Chưa ghi gì cả — bấm “Nhập dữ liệu” để lưu vào hệ thống."}
      </p>
      <div className="mt-3">
        {ENTITY_LABELS.map(({ key, label }) => (
          <EntityRow key={key} label={label} entity={report[key]} />
        ))}
      </div>
      {report.contacts_without_phone > 0 ? (
        <PhonelessContactsNotice
          count={report.contacts_without_phone}
          committed={report.committed}
        />
      ) : null}
      {report.placeholders.length > 0 ? (
        <PlaceholderNotice phones={report.placeholders} committed={report.committed} />
      ) : null}
    </HvCard>
  );
}

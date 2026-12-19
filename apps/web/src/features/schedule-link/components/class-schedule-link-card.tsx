import { useState } from "react";

import {
  HvButton,
  HvCard,
  HvConfirmDialog,
  HvNotice,
  HvStateBlock,
  hvToast,
} from "@/components/hv";
import { Input } from "@/components/ui/input";
import { apiErrorMessage } from "@/lib/api/errors";
import { copyToClipboard } from "@/lib/utils";

import {
  useClassScheduleLink,
  useIssueClassScheduleLink,
  useRevokeClassScheduleLink,
} from "../hooks/use-class-schedule-link";

interface ClassScheduleLinkCardProps {
  classId: string;
  /** The class's status and end date: together they decide whether a link opens. */
  status: string;
  endDate: string | null;
}

function fullDate(iso: string): string {
  const [year, month, day] = iso.split("-");
  return year && month && day ? `${day}/${month}/${year}` : iso;
}

type Confirming = "rotate" | "revoke" | null;

/**
 * "Chia sẻ lịch học": the center owner's control over the class's public
 * schedule link. Render it for the owner only — the API refuses everyone else.
 */
export function ClassScheduleLinkCard({ classId, status, endDate }: ClassScheduleLinkCardProps) {
  const link = useClassScheduleLink(classId, `${status}|${endDate ?? ""}`);
  const issue = useIssueClassScheduleLink(classId);
  const revoke = useRevokeClassScheduleLink(classId);
  const [confirming, setConfirming] = useState<Confirming>(null);
  const busy = issue.isPending || revoke.isPending;

  function handleIssue(successMessage: string) {
    issue.mutate(undefined, {
      onSuccess: () => hvToast(successMessage, { variant: "success" }),
      // A 409 carries the reason (class archived, or ended over three days ago).
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không tạo được link. Thử lại sau."), { variant: "danger" }),
      onSettled: () => setConfirming(null),
    });
  }

  function handleRevoke() {
    revoke.mutate(undefined, {
      onSuccess: () => hvToast("Đã tắt chia sẻ lịch học", { variant: "success" }),
      onError: (error) =>
        hvToast(apiErrorMessage(error, "Không tắt được chia sẻ. Thử lại sau."), {
          variant: "danger",
        }),
      onSettled: () => setConfirming(null),
    });
  }

  async function handleCopy(url: string) {
    const copied = await copyToClipboard(url);
    hvToast(copied ? "Đã sao chép link" : "Không sao chép được, hãy chọn và chép thủ công", {
      variant: copied ? "success" : "danger",
    });
  }

  return (
    <HvCard as="section" aria-label="Chia sẻ lịch học">
      <h2 className="font-display text-[length:var(--text-sm)] font-bold text-ink-900">
        Chia sẻ lịch học
      </h2>
      <div className="mt-3 flex flex-col gap-3">
        {link.isPending ? (
          <HvStateBlock state="loading" compact title="Đang tải link chia sẻ…" />
        ) : link.isError ? (
          <HvStateBlock
            state="error"
            compact
            title="Không tải được link chia sẻ"
            onRetry={() => void link.refetch()}
          />
        ) : link.data.url === null ? (
          <>
            <p className="text-[length:var(--text-xs)] text-ink-500">
              Tạo một link để phụ huynh xem lịch học của lớp mà không cần đăng nhập. Trang chỉ hiện
              tên trung tâm, tên lớp, phòng và giờ học.
            </p>
            <HvButton
              type="button"
              size="sm"
              className="self-start"
              disabled={busy}
              onClick={() => handleIssue("Đã tạo link chia sẻ")}
            >
              Tạo link
            </HvButton>
          </>
        ) : (
          <>
            {link.data.active ? (
              <>
                <div className="flex items-center gap-2">
                  <Input
                    readOnly
                    value={link.data.url}
                    aria-label="Link lịch học"
                    onFocus={(event) => event.target.select()}
                  />
                  <HvButton
                    type="button"
                    variant="secondary"
                    size="sm"
                    className="shrink-0"
                    onClick={() => void handleCopy(link.data.url!)}
                  >
                    Sao chép
                  </HvButton>
                </div>
                <p className="text-[length:var(--text-xs)] text-ink-500">
                  {link.data.expires_on
                    ? `Hết hạn ngày ${fullDate(link.data.expires_on)} (3 ngày sau ngày kết thúc lớp).`
                    : "Không hết hạn vì lớp chưa có ngày kết thúc."}
                </p>
                <HvNotice tone="warning">
                  Ai có link đều xem được giờ và phòng học của lớp. Chỉ gửi cho phụ huynh, và đổi
                  link nếu nó bị chuyển ra ngoài.
                </HvNotice>
              </>
            ) : (
              <HvNotice tone="warning" title="Link hiện không mở được">
                Lớp đã lưu trữ hoặc đã kết thúc quá 3 ngày, nên phụ huynh mở link sẽ thấy thông báo
                link không còn hiệu lực.
              </HvNotice>
            )}
            <div className="flex flex-wrap gap-2">
              {link.data.active ? (
                <HvButton
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  onClick={() => setConfirming("rotate")}
                >
                  Đổi link
                </HvButton>
              ) : null}
              <HvButton
                type="button"
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() => setConfirming("revoke")}
              >
                Tắt chia sẻ
              </HvButton>
            </div>
          </>
        )}
      </div>

      <HvConfirmDialog
        open={confirming === "rotate"}
        onOpenChange={(open) => setConfirming(open ? "rotate" : null)}
        title="Đổi link chia sẻ?"
        description="Link cũ ngừng hoạt động ngay. Bạn cần gửi link mới cho phụ huynh."
        confirmLabel="Đổi link"
        pending={issue.isPending}
        onConfirm={() => handleIssue("Đã đổi link chia sẻ")}
      />
      <HvConfirmDialog
        open={confirming === "revoke"}
        onOpenChange={(open) => setConfirming(open ? "revoke" : null)}
        title="Tắt chia sẻ lịch học?"
        description="Link ngừng hoạt động ngay với mọi người đang giữ nó."
        confirmLabel="Tắt chia sẻ"
        tone="danger"
        pending={revoke.isPending}
        onConfirm={handleRevoke}
      />
    </HvCard>
  );
}

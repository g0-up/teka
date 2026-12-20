import { useMemo, useState } from "react";
import { Link } from "react-router";

import { HvBadge, HvButton, HvModal, HvNotice, hvToast } from "@/components/hv";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError } from "@/lib/api/errors";
import { cn, foldVietnamese } from "@/lib/utils";

import { useBindClassZaloGroup, useGroupCandidates } from "../hooks/use-class-zalo-group";
import {
  E2EE_UNSUPPORTED,
  GROUP_LOCKED_FOR_MEMBER,
  groupErrorMessage,
  MENTION_ALL_UNAVAILABLE,
  needsZaloRelink,
  PROFILE_ZALO_PATH,
  ROLE_LABELS,
} from "../lib/group-notice-copy";
import { groupBoundDetailsSchema, type CandidateGroup } from "../schemas/group-notice-schemas";

interface GroupPickerDialogProps {
  classId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/** Why a row cannot be picked, or null when it can. */
function blockedReason(group: CandidateGroup, classId: string): string | null {
  if (group.disabled_reason === "e2ee" || group.e2ee) return E2EE_UNSUPPORTED;
  // The send pre-flight refuses exactly this pair with GROUP_LOCKED.
  if (group.locked && group.role === "member") return GROUP_LOCKED_FOR_MEMBER;
  if (group.bound_class && group.bound_class.id !== classId) {
    return `Đang gắn với lớp ${group.bound_class.name}. Muốn chuyển nhóm sang lớp này, hãy bỏ gắn ở lớp đó trước.`;
  }
  return null;
}

function bindErrorMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === "GROUP_BOUND") {
    const details = groupBoundDetailsSchema.safeParse(error.details);
    if (details.success) {
      return `Nhóm này đang gắn với lớp ${details.data.bound_class.name}. Hãy bỏ gắn ở lớp đó trước.`;
    }
  }
  return groupErrorMessage(error);
}

/**
 * The owner's Zalo groups, read live when the dialog opens and dropped when it
 * closes. Search ignores Vietnamese diacritics, so "hoa" finds "Hóa".
 */
export function GroupPickerDialog({ classId, open, onOpenChange }: GroupPickerDialogProps) {
  const candidates = useGroupCandidates(classId, open);
  const bind = useBindClassZaloGroup(classId);
  const [query, setQuery] = useState("");

  const visible = useMemo(() => {
    const groups = candidates.data ?? [];
    const folded = foldVietnamese(query.trim());
    return folded === "" ? groups : groups.filter((g) => foldVietnamese(g.name).includes(folded));
  }, [candidates.data, query]);

  function handleOpenChange(next: boolean) {
    if (!next) setQuery("");
    onOpenChange(next);
  }

  function handlePick(group: CandidateGroup) {
    bind.mutate(group.group_id, {
      onSuccess: (bound) => {
        hvToast(`Đã gắn nhóm ${bound.group_name ?? group.name}`, { variant: "success" });
        handleOpenChange(false);
      },
      onError: (error) => {
        hvToast(bindErrorMessage(error), { variant: "danger" });
        // The list no longer matches Zalo or the other classes: read it again
        // so the row that was refused shows why.
        if (
          error instanceof ApiError &&
          (error.code === "GROUP_BOUND" || error.code === "GROUP_NOT_FOUND")
        ) {
          void candidates.refetch();
        }
      },
    });
  }

  return (
    <HvModal
      open={open}
      onOpenChange={handleOpenChange}
      title="Chọn nhóm Zalo cho lớp"
      description="Danh sách lấy trực tiếp từ tài khoản Zalo đang liên kết của bạn."
      size="lg"
    >
      {candidates.isPending ? (
        <div role="status" aria-live="polite" className="flex flex-col gap-2">
          <span className="sr-only">Đang tải danh sách nhóm…</span>
          {[0, 1, 2].map((row) => (
            <Skeleton key={row} className="h-16 w-full rounded-[var(--radius-lg)]" />
          ))}
        </div>
      ) : candidates.isError ? (
        <HvNotice tone="danger" title="Không tải được danh sách nhóm">
          <p>{groupErrorMessage(candidates.error)}</p>
          <div className="mt-2">
            {needsZaloRelink(candidates.error) ? (
              <Link to={PROFILE_ZALO_PATH} className="font-bold underline">
                Mở hồ sơ để liên kết Zalo
              </Link>
            ) : (
              <HvButton
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => void candidates.refetch()}
              >
                Thử lại
              </HvButton>
            )}
          </div>
        </HvNotice>
      ) : (
        <div className="flex flex-col gap-3">
          <Input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Tìm theo tên nhóm"
            aria-label="Tìm nhóm Zalo"
          />
          {visible.length === 0 ? (
            <p className="py-4 text-center text-[length:var(--text-sm)] text-ink-500">
              {candidates.data.length === 0
                ? "Tài khoản Zalo của bạn chưa ở trong nhóm nào."
                : "Không có nhóm nào khớp."}
            </p>
          ) : (
            <ul aria-label="Nhóm Zalo" className="flex flex-col gap-2">
              {visible.map((group) => (
                <CandidateRow
                  key={group.group_id}
                  group={group}
                  classId={classId}
                  pending={bind.isPending}
                  onPick={() => handlePick(group)}
                />
              ))}
            </ul>
          )}
        </div>
      )}
    </HvModal>
  );
}

interface CandidateRowProps {
  group: CandidateGroup;
  classId: string;
  pending: boolean;
  onPick: () => void;
}

function CandidateRow({ group, classId, pending, onPick }: CandidateRowProps) {
  const blocked = blockedReason(group, classId);
  const current = group.bound_class?.id === classId;

  return (
    <li
      aria-label={group.name}
      className={cn(
        "flex items-start gap-3 rounded-[var(--radius-lg)] border-2 border-line-200 p-3",
        blocked && "bg-cream-100 opacity-70",
      )}
    >
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="break-words font-bold text-ink-900">{group.name}</span>
          {group.community ? (
            <HvBadge variant="info" size="sm">
              Cộng đồng
            </HvBadge>
          ) : null}
          {current ? (
            <HvBadge variant="success" size="sm">
              Nhóm hiện tại
            </HvBadge>
          ) : null}
        </div>
        <p className="mt-0.5 text-[length:var(--text-xs)] text-ink-500">
          {group.member_count} thành viên · {ROLE_LABELS[group.role]}
        </p>
        {blocked ? (
          <p className="mt-1 text-[length:var(--text-xs)] text-ink-700">{blocked}</p>
        ) : !group.may_mention_all ? (
          <p className="mt-1 text-[length:var(--text-xs)] text-sun-600">
            {MENTION_ALL_UNAVAILABLE}
          </p>
        ) : null}
      </div>
      {blocked ? null : (
        <HvButton
          type="button"
          size="sm"
          variant={current ? "secondary" : "primary"}
          className="shrink-0"
          disabled={pending}
          aria-label={`${current ? "Chọn lại" : "Chọn"} nhóm ${group.name}`}
          onClick={onPick}
        >
          {current ? "Chọn lại" : "Chọn"}
        </HvButton>
      )}
    </li>
  );
}

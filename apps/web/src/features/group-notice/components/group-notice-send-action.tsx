import { useState } from "react";
import { Link } from "react-router";

import { HvButton } from "@/components/hv";
import { cn } from "@/lib/utils";

import { useClassZaloGroup } from "../hooks/use-class-zalo-group";
import { classSettingsPath } from "../lib/group-notice-copy";

import { GroupNoticeSendDialog } from "./group-notice-send-dialog";

export interface GroupNoticeSendActionProps {
  classId: string;
  /** The cycle or month whose notice is sent. */
  periodId: string;
  /** Only the center owner sends; nothing renders for anyone else. */
  isOwner: boolean;
  className?: string;
}

/**
 * "Gửi vào nhóm Zalo" for one class and period. Without a bound group it
 * renders a hint that links to the class page, where the group is picked.
 */
export function GroupNoticeSendAction({ isOwner, ...props }: GroupNoticeSendActionProps) {
  return isOwner ? <OwnerSendAction {...props} /> : null;
}

function OwnerSendAction({
  classId,
  periodId,
  className,
}: Omit<GroupNoticeSendActionProps, "isOwner">) {
  const group = useClassZaloGroup(classId);
  const [open, setOpen] = useState(false);

  if (!group.data) return null;
  const groupName = group.data.group_name;
  if (groupName === null) {
    return (
      <p className={cn("text-[length:var(--text-xs)] text-ink-500", className)}>
        Chưa gắn nhóm Zalo.{" "}
        <Link to={classSettingsPath(classId)} className="font-bold text-ink-700 underline">
          Chọn nhóm cho lớp
        </Link>
      </p>
    );
  }

  return (
    <>
      <HvButton
        type="button"
        variant="secondary"
        size="sm"
        className={className}
        onClick={() => setOpen(true)}
      >
        Gửi vào nhóm Zalo
      </HvButton>
      <GroupNoticeSendDialog
        classId={classId}
        periodId={periodId}
        groupName={groupName}
        open={open}
        onOpenChange={setOpen}
      />
    </>
  );
}

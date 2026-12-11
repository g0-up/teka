import { useState } from "react";

import {
  HvBadge,
  type HvBadgeVariant,
  HvCard,
  hvTableClasses,
  HvTableScroll,
} from "@/components/hv";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { cn, formatDateTime } from "@/lib/utils";

import { actorLabel } from "../lib/actor-label";
import type { AuditLog } from "../schemas/audit-schemas";

const headCell = hvTableClasses.headCell({ density: "compact" });
const bodyCell = hvTableClasses.cell({ density: "compact" });

function statusVariant(code: number): HvBadgeVariant {
  if (code >= 500) {
    return "danger";
  }
  if (code >= 400) {
    return "warning";
  }
  return "success";
}

export function AuditTable({ logs }: { logs: AuditLog[] }) {
  const [expandedId, setExpandedId] = useState<string | null>(null);

  return (
    <HvCard variant="flat" padding="none">
      <HvTableScroll aria-label="Bảng nhật ký hoạt động">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className={headCell}>Thời gian</TableHead>
              <TableHead className={headCell}>Người thao tác</TableHead>
              <TableHead className={headCell}>Hành động</TableHead>
              <TableHead className={headCell}>Đối tượng</TableHead>
              <TableHead className={headCell}>Trạng thái</TableHead>
              <TableHead className={headCell}>IP</TableHead>
              <TableHead className={cn(headCell, "w-px")} />
            </TableRow>
          </TableHeader>
          <TableBody>
            {logs.map((log) => (
              <AuditRow
                key={log.id}
                log={log}
                expanded={expandedId === log.id}
                onToggle={() => setExpandedId(expandedId === log.id ? null : log.id)}
              />
            ))}
          </TableBody>
        </Table>
      </HvTableScroll>
    </HvCard>
  );
}

function AuditRow({
  log,
  expanded,
  onToggle,
}: {
  log: AuditLog;
  expanded: boolean;
  onToggle: () => void;
}) {
  return (
    <>
      <TableRow>
        <TableCell className={cn(bodyCell, "text-ink-500")}>
          {formatDateTime(log.occurred_at)}
        </TableCell>
        <TableCell className={cn(bodyCell, "font-semibold text-ink-900")}>
          {actorLabel(log)}
        </TableCell>
        <TableCell className={cn(bodyCell, "font-mono text-[length:var(--text-xs)]")}>
          {log.action}
        </TableCell>
        <TableCell className={cn(bodyCell, "text-ink-500")}>{log.entity_type || "—"}</TableCell>
        <TableCell className={bodyCell}>
          <HvBadge variant={statusVariant(log.status_code)} size="sm">
            {log.status_code}
          </HvBadge>
        </TableCell>
        <TableCell className={cn(bodyCell, "font-mono text-[length:var(--text-xs)] text-ink-500")}>
          {log.ip}
        </TableCell>
        <TableCell className={bodyCell}>
          <button
            type="button"
            onClick={onToggle}
            aria-expanded={expanded}
            aria-label={`Chi tiết ${log.action}`}
            aria-controls={expanded ? `audit-details-${log.id}` : undefined}
            className="rounded-[var(--radius-md)] px-2 py-1 text-[length:var(--text-2xs)] font-semibold text-mint-600 hover:bg-mint-50"
          >
            Chi tiết
          </button>
        </TableCell>
      </TableRow>
      {expanded ? (
        <TableRow>
          <TableCell colSpan={7} className={cn(bodyCell, "bg-cream-100")}>
            <div
              id={`audit-details-${log.id}`}
              className="space-y-2 py-1 text-[length:var(--text-xs)]"
            >
              <p className="font-mono text-ink-900">
                {log.method} {log.path}
              </p>
              <p className="text-ink-500">
                {log.entity_type
                  ? `Đối tượng: ${log.entity_type}${log.entity_id ? ` (${log.entity_id})` : ""} · `
                  : ""}
                Vai trò: {log.actor_role}
              </p>
              <p className="text-ink-500">{log.user_agent}</p>
              {log.metadata ? (
                <pre className="rounded-[var(--radius-md)] bg-white p-3 font-mono text-[length:var(--text-2xs)] text-ink-700">
                  {JSON.stringify(log.metadata, null, 2)}
                </pre>
              ) : null}
            </div>
          </TableCell>
        </TableRow>
      ) : null}
    </>
  );
}

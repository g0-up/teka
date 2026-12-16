import { Link, useParams, useSearchParams } from "react-router";
import { z } from "zod";

import {
  HvButton,
  HvSegmented,
  HvStateBlock,
  HvTabPanel,
  type HvSegmentedOption,
} from "@/components/hv";
import { useCenterContext } from "@/features/center";
import { TuitionConfigCard } from "@/features/tuition";
import { ApiError } from "@/lib/api/errors";
import { withFirstPage } from "@/lib/hooks/use-page-params";
import { localTodayIso } from "@/lib/utils";

import { ClassChatPanel } from "../components/class-chat-panel";
import { ClassDetailHeader } from "../components/class-detail-header";
import { ClassDialog } from "../components/class-dialog";
import { ClassDocumentsTab } from "../components/class-documents-tab";
import { ClassHomeworkTab } from "../components/class-homework-tab";
import { ClassInfoTab } from "../components/class-info-tab";
import { ClassSessionsTab } from "../components/class-sessions-tab";
import { ClassStudentsTab } from "../components/class-students-tab";
import { useClass, useUpdateClass } from "../hooks/use-classes";
import { canWriteClass } from "../lib/class-permissions";
import { activeScheduleRows } from "../lib/schedule-diff";
import { toClassUpdateInput, type Class } from "../schemas/roster-schemas";

const tabs = ["info", "students", "sessions", "tuition", "chat", "homework", "documents"] as const;
type Tab = (typeof tabs)[number];

const tabSchema = z.enum(tabs).catch("info");

const tabOptions: HvSegmentedOption<string>[] = [
  { value: "info", label: "Thông tin" },
  { value: "students", label: "Học viên" },
  { value: "sessions", label: "Buổi học" },
  { value: "tuition", label: "Học phí" },
  { value: "chat", label: "Chat" },
  { value: "homework", label: "Bài tập" },
  { value: "documents", label: "Tài liệu" },
];

const TAB_ID_BASE = "class-detail";

interface ClassTuitionTabProps {
  klass: Class;
  today: string;
  isOwner: boolean;
  /** May edit the class itself, so may change a per-session price. */
  canEditClass: boolean;
}

/**
 * The "Học phí" tab. The owner configures the setting through the tuition
 * endpoint; a class editor changes only the price, through the class update.
 */
function ClassTuitionTab({ klass, today, isOwner, canEditClass }: ClassTuitionTabProps) {
  const updateClass = useUpdateClass(klass.id);
  const weekdays = activeScheduleRows(klass.schedules, today).map((row) => row.weekday);

  return (
    <TuitionConfigCard
      classId={klass.id}
      classTitle={klass.name}
      tuition={klass.tuition}
      defaultUnitPrice={klass.default_unit_price}
      weekdays={weekdays}
      scheduled={klass.study_mode === "scheduled"}
      canConfigure={isOwner}
      onSavePrice={
        canEditClass
          ? (price) =>
              updateClass.mutateAsync({
                ...toClassUpdateInput(klass, {}),
                default_unit_price: price,
              })
          : undefined
      }
    />
  );
}

/** `/classes/:id` — header and the tabs of a class. */
export function ClassDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const tab: Tab = tabSchema.parse(searchParams.get("tab") ?? undefined);
  const { isOwner, has } = useCenterContext();
  const klass = useClass(id);
  const today = localTodayIso();

  function setEdit(open: boolean) {
    const params = new URLSearchParams(searchParams);
    if (open) params.set("edit", "1");
    else params.delete("edit");
    setSearchParams(params, { replace: true });
  }

  function selectTab(next: string) {
    // The page belongs to the tab it was set on.
    const params = withFirstPage(new URLSearchParams(searchParams));
    if (next === "info") {
      params.delete("tab");
    } else {
      params.set("tab", next);
    }
    setSearchParams(params, { replace: true });
  }

  if (klass.isPending) {
    return <HvStateBlock state="loading" title="Đang tải lớp" />;
  }
  if (klass.isError) {
    const notFound = klass.error instanceof ApiError && klass.error.status === 404;
    return (
      <HvStateBlock
        state="error"
        title={notFound ? "Không tìm thấy lớp" : "Không tải được lớp"}
        description={
          notFound
            ? "Lớp có thể đã bị xoá hoặc đường dẫn không đúng."
            : "Kiểm tra kết nối rồi thử lại."
        }
        action={
          <div className="flex flex-wrap items-center justify-center gap-3">
            {notFound ? null : (
              <HvButton
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => void klass.refetch()}
              >
                Thử lại
              </HvButton>
            )}
            <Link
              to="/classes"
              className="font-display text-[length:var(--text-xs)] font-bold text-mint-600 hover:underline"
            >
              Về danh sách lớp học
            </Link>
          </div>
        }
      />
    );
  }

  const canWrite = canWriteClass(isOwner, klass.data);

  return (
    <div className="flex flex-col gap-4">
      <ClassDetailHeader klass={klass.data} canWrite={canWrite} onEdit={() => setEdit(true)} />

      <HvSegmented
        variant="tabs"
        idBase={TAB_ID_BASE}
        aria-label="Các mục của lớp"
        options={tabOptions}
        value={tab}
        onValueChange={selectTab}
      />

      <HvTabPanel idBase={TAB_ID_BASE} value={tab}>
        {tab === "info" ? (
          <ClassInfoTab
            klass={klass.data}
            today={today}
            canWrite={canWrite}
            isOwner={isOwner}
            canReadAudit={has("audit.read")}
            canReadLibrary={has("library.read")}
            onEdit={() => setEdit(true)}
          />
        ) : tab === "students" ? (
          <ClassStudentsTab klass={klass.data} />
        ) : tab === "sessions" ? (
          <ClassSessionsTab klass={klass.data} today={today} />
        ) : tab === "tuition" ? (
          <ClassTuitionTab
            klass={klass.data}
            today={today}
            isOwner={isOwner}
            canEditClass={canWrite && has("classes.edit")}
          />
        ) : tab === "chat" ? (
          <ClassChatPanel
            klass={klass.data}
            canPost={has("class_messages.post")}
            isOwner={isOwner}
          />
        ) : tab === "homework" ? (
          <ClassHomeworkTab klass={klass.data} />
        ) : (
          <ClassDocumentsTab klass={klass.data} />
        )}
      </HvTabPanel>
      {canWrite ? (
        <ClassDialog
          mode="edit"
          classId={klass.data.id}
          open={searchParams.get("edit") === "1"}
          onOpenChange={setEdit}
        />
      ) : null}
    </div>
  );
}

import { Navigate, useSearchParams } from "react-router";

import { HvPageHeader, HvStateBlock } from "@/components/hv";
import { useCenterContext } from "@/features/center";

import { ExercisesBank } from "../components/exercises-bank";
import { MaterialsBank } from "../components/materials-bank";
import { TemplateCards } from "../components/template-cards";

export type LibraryTab = "templates" | "materials" | "exercises";

const TAB_META: Record<LibraryTab, { path: string; title: string; description: string }> = {
  templates: {
    path: "/library",
    title: "Chương trình mẫu",
    description:
      "Khung buổi học dùng lại cho nhiều lớp. Mỗi chương trình chỉ tham chiếu tới hai ngân hàng, không giữ bản sao.",
  },
  materials: {
    path: "/library/materials",
    title: "Ngân hàng nội dung",
    description: "Video, tài liệu và liên kết của trung tâm, sẵn để gắn vào buổi học mẫu.",
  },
  exercises: {
    path: "/library/exercises",
    title: "Ngân hàng bài tập",
    description: "Bài tập có mã, kỹ năng và cấp độ, sẵn để gắn vào buổi học mẫu.",
  },
};

/**
 * `/library` · `/library/materials` · `/library/exercises` — the center's
 * program templates plus the two shared banks they only ever reference (never
 * copy). Each catalog is its own route with its own nav entry, titled after it.
 */
export function LibraryPage({ tab }: { tab: LibraryTab }) {
  const [searchParams] = useSearchParams();
  const { has, isResolved } = useCenterContext();
  const canEdit = has("library.edit");

  // `/library` used to carry every tab behind `?tab=`; keep old links and
  // bookmarks working by redirecting once to the tab's own route, and keep
  // any other query param (e.g. a search term) that rode along with it.
  if (tab === "templates") {
    const legacyTab = searchParams.get("tab");
    if (legacyTab !== null) {
      const target: LibraryTab =
        legacyTab === "materials" || legacyTab === "exercises" ? legacyTab : "templates";
      const rest = new URLSearchParams(searchParams);
      rest.delete("tab");
      return <Navigate to={{ pathname: TAB_META[target].path, search: rest.toString() }} replace />;
    }
  }

  const { title, description } = TAB_META[tab];

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader title={title} description={description} />

      {!isResolved ? (
        <HvStateBlock state="loading" title="Đang tải học liệu…" />
      ) : tab === "templates" ? (
        <TemplateCards canEdit={canEdit} />
      ) : tab === "materials" ? (
        <MaterialsBank canEdit={canEdit} />
      ) : (
        <ExercisesBank canEdit={canEdit} />
      )}
    </div>
  );
}

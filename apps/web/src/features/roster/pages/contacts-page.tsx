import { Navigate } from "react-router";

import { HvCard, HvPageHeader } from "@/components/hv";
import { Input } from "@/components/ui/input";
import { useCenterContext } from "@/features/center";

import { ContactsList } from "../components/contacts-list";
import { useUrlSearchQuery } from "../hooks/use-url-search-query";

const SEARCH_LABEL = "Tìm theo tên hoặc số điện thoại";

/**
 * "Phụ huynh": the center's contacts, for viewers holding contacts.view_all.
 * The guard is a shell around the content so no contact query mounts for a
 * viewer without the key.
 */
export function ContactsPage() {
  const { has, isResolved, isError } = useCenterContext();

  if (!isResolved && !isError) {
    return null;
  }
  if (!has("contacts.view_all")) {
    return <Navigate to="/students" replace />;
  }
  return <ContactsPageContent />;
}

function ContactsPageContent() {
  const { isOwner, has } = useCenterContext();
  const { query, setQuery, urlQuery } = useUrlSearchQuery();

  return (
    <div className="flex flex-col gap-4">
      <HvPageHeader
        title="Phụ huynh"
        description={
          has("billing.view_all")
            ? "Người liên hệ của học sinh: số điện thoại, tên Zalo và khoản còn nợ trong tháng."
            : "Người liên hệ của học sinh: số điện thoại và tên Zalo."
        }
      />
      <HvCard className="px-[18px] py-3.5">
        <Input
          type="search"
          aria-label={SEARCH_LABEL}
          placeholder={SEARCH_LABEL}
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          className="min-h-11 min-w-0 px-3.5 text-[length:var(--text-xs)]"
        />
      </HvCard>
      <ContactsList
        query={urlQuery}
        canCreate={isOwner}
        canSeeDebt={has("billing.view_all")}
        canMapZalo={has("reports.send")}
      />
    </div>
  );
}

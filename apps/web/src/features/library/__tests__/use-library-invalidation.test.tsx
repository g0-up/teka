import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { useAuthStore } from "@/features/auth";
import { API_URL, fail } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { signInAs, testPrimaryTeacher } from "@/test/utils";

import {
  exercisesKeys,
  lessonsKeys,
  materialsKeys,
  templatesKeys,
  useCreateMaterial,
  useSetLogFields,
  versionsKeys,
} from "../hooks/use-library";
import type { MaterialInput } from "../schemas/library-schemas";
import {
  libraryHandlers,
  resetLibraryStore,
  templateToan6,
  versionToan6Draft,
} from "./library-handlers";

beforeEach(() => {
  resetLibraryStore();
  server.use(...libraryHandlers);
  signInAs(testPrimaryTeacher);
});

afterEach(() => {
  useAuthStore.getState().clearSession();
});

function seededClient(keys: readonly (readonly unknown[])[]) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, staleTime: 30_000 },
      mutations: { retry: false },
    },
  });
  for (const key of keys) queryClient.setQueryData(key, {});
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
}

function expectInvalidated(
  queryClient: QueryClient,
  keys: readonly (readonly unknown[])[],
  invalidated: boolean,
) {
  for (const key of keys) {
    expect(queryClient.getQueryState(key)?.isInvalidated, JSON.stringify(key)).toBe(invalidated);
  }
}

const materialInput: MaterialInput = {
  title: "Phiếu ôn tập",
  kind: "doc",
  url: "https://example.com/on-tap.pdf",
  description: null,
  tags: [],
};

describe("library write hooks", () => {
  it("marks the catalog list and every lesson/version detail stale after a catalog write", async () => {
    const staleKeys = [
      materialsKeys.list({}),
      lessonsKeys.detail("lesson-1"),
      versionsKeys.detail(versionToan6Draft.id),
    ];
    const freshKeys = [exercisesKeys.list({}), templatesKeys.lists()];
    const { queryClient, wrapper } = seededClient([...staleKeys, ...freshKeys]);

    const { result } = renderHook(() => useCreateMaterial(), { wrapper });
    act(() => {
      result.current.mutate(materialInput);
    });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expectInvalidated(queryClient, staleKeys, true);
    expectInvalidated(queryClient, freshKeys, false);
  });

  it("still marks the version stale when the write is rejected, so a locked version refetches", async () => {
    server.use(
      http.put(`${API_URL}/library/versions/:vid/log-fields`, () =>
        HttpResponse.json(fail("VERSION_LOCKED", "phiên bản đã phát hành"), { status: 409 }),
      ),
    );
    const staleKeys = [
      versionsKeys.detail(versionToan6Draft.id),
      versionsKeys.list(templateToan6.id),
    ];
    const freshKeys = [lessonsKeys.list(versionToan6Draft.id), templatesKeys.lists()];
    const { queryClient, wrapper } = seededClient([...staleKeys, ...freshKeys]);

    const { result } = renderHook(() => useSetLogFields(versionToan6Draft.id, templateToan6.id), {
      wrapper,
    });
    act(() => {
      result.current.mutate([]);
    });

    await waitFor(() => expect(result.current.isError).toBe(true));
    expectInvalidated(queryClient, staleKeys, true);
    expectInvalidated(queryClient, freshKeys, false);
  });
});

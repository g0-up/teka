import { afterEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api/client";

import {
  getGroupCandidates,
  sendGroupNotice,
  ZALO_GROUP_TIMEOUT_MS,
} from "../api/group-notice-api";
import { CLASS_ID, makeRecord, PERIOD_ID } from "./group-notice-handlers";

/** The server's longest budget: a group send of about 28s. */
const SERVER_SEND_BUDGET_MS = 28_000;

afterEach(() => vi.restoreAllMocks());

describe("group notice api timeouts", () => {
  it("waits longer than the server may take to send", async () => {
    const post = vi
      .spyOn(apiClient, "post")
      .mockResolvedValue({ data: { success: true, data: makeRecord() } });

    await sendGroupNotice(CLASS_ID, PERIOD_ID, false);

    expect(post).toHaveBeenCalledWith(
      `/classes/${CLASS_ID}/group-notices`,
      { period_id: PERIOD_ID, resend: false },
      { timeout: ZALO_GROUP_TIMEOUT_MS },
    );
    expect(ZALO_GROUP_TIMEOUT_MS).toBeGreaterThan(SERVER_SEND_BUDGET_MS);
  });

  it("waits longer than the server may take to list the groups", async () => {
    const get = vi
      .spyOn(apiClient, "get")
      .mockResolvedValue({ data: { success: true, data: { groups: [] } } });

    await getGroupCandidates(CLASS_ID);

    expect(get).toHaveBeenCalledWith(`/classes/${CLASS_ID}/zalo-group/candidates`, {
      timeout: ZALO_GROUP_TIMEOUT_MS,
    });
  });
});

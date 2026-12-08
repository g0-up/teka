import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { collectEdges, findCycles, readFeatureSources } from "./check-feature-cycles.mjs";

/** @param {string} feature @param {string} source */
const file = (feature, source, name = "index.ts") => ({
  feature,
  file: `src/features/${feature}/${name}`,
  source,
});

describe("collectEdges", () => {
  it("counts static imports, re-exports, dynamic and side-effect imports", () => {
    const edges = collectEdges([
      file(
        "roster",
        [
          'import { useCenter } from "@/features/center";',
          'export { teachingKeys } from "@/features/teaching";',
          'const page = () => import("@/features/library/routes");',
          'import "@/features/zalo";',
          "import type { Period } from '@/features/billing';",
        ].join("\n"),
      ),
    ]);

    expect(edges).toEqual([
      { from: "roster", to: "center", file: "src/features/roster/index.ts", line: 1 },
      { from: "roster", to: "teaching", file: "src/features/roster/index.ts", line: 2 },
      { from: "roster", to: "library", file: "src/features/roster/index.ts", line: 3 },
      { from: "roster", to: "zalo", file: "src/features/roster/index.ts", line: 4 },
      { from: "roster", to: "billing", file: "src/features/roster/index.ts", line: 5 },
    ]);
  });

  it("ignores imports of the file's own feature and non-feature aliases", () => {
    const edges = collectEdges([
      file(
        "roster",
        [
          'import { contactsKeys } from "@/features/roster";',
          'import { HvButton } from "@/components/hv";',
          'import { apiClient } from "@/lib/api/client";',
          'import { featuresFlag } from "@/features-flags";',
        ].join("\n"),
      ),
    ]);

    expect(edges).toEqual([]);
  });

  it("spans multi-line import clauses and reports the line of the specifier", () => {
    const edges = collectEdges([
      file(
        "dashboard",
        ["import {", "  sessionsKeys,", "  useSession,", '} from "@/features/sessions";'].join(
          "\n",
        ),
      ),
    ]);

    expect(edges).toEqual([
      { from: "dashboard", to: "sessions", file: "src/features/dashboard/index.ts", line: 4 },
    ]);
  });

  it("resolves relative imports that leave the feature and ignores ones that stay", () => {
    const edges = collectEdges([
      file(
        "roster",
        [
          'import { useCenter } from "../../center";',
          'import { teachingKeys } from "../../teaching/api/keys";',
          'import { ContactsTab } from "../components/contacts-tab";',
          'import { rosterKeys } from "..";',
          'import { client } from "../../../lib/api/client";',
        ].join("\n"),
        "hooks/use-roster.ts",
      ),
    ]);

    expect(edges.map(({ to, line }) => ({ to, line }))).toEqual([
      { to: "center", line: 1 },
      { to: "teaching", line: 2 },
    ]);
  });

  it("counts a template-literal dynamic import and skips imports inside comments", () => {
    const edges = collectEdges([
      file(
        "billing",
        [
          "// moved from import '@/features/roster'",
          '/* import("@/features/zalo") */',
          "const page = () => import(`@/features/library/routes`);",
          "const lazy = (name) => import(`@/features/${name}`);",
        ].join("\n"),
      ),
    ]);

    expect(edges.map(({ to, line }) => ({ to, line }))).toEqual([{ to: "library", line: 3 }]);
  });

  it("finds a cycle that one side closes through a relative import", () => {
    const edges = collectEdges([
      file("a", 'import { b } from "@/features/b";'),
      file("b", 'import { a } from "../../a/hooks/x";', "y/y.ts"),
    ]);

    expect(findCycles(edges).map((cycle) => cycle.features)).toEqual([["a", "b"]]);
  });
});

describe("findCycles", () => {
  /** @param {string} from @param {string} to */
  const edge = (from, to, line = 1) => ({ from, to, file: `src/features/${from}/index.ts`, line });

  it("returns nothing for an acyclic graph", () => {
    expect(findCycles([edge("a", "b"), edge("b", "c"), edge("a", "c"), edge("d", "a")])).toEqual(
      [],
    );
  });

  it("returns nothing when there are no edges", () => {
    expect(findCycles([])).toEqual([]);
  });

  it("reports a two-feature cycle with every edge inside it", () => {
    const cycles = findCycles([
      edge("roster", "collections", 5),
      edge("collections", "roster", 7),
      edge("collections", "roster", 3),
      edge("collections", "billing"),
    ]);

    expect(cycles).toEqual([
      {
        features: ["collections", "roster"],
        edges: [
          edge("collections", "roster", 3),
          edge("collections", "roster", 7),
          edge("roster", "collections", 5),
        ],
      },
    ]);
  });

  it("groups a longer loop into one component and keeps separate loops apart", () => {
    const cycles = findCycles([
      edge("a", "b"),
      edge("b", "c"),
      edge("c", "a"),
      edge("c", "d"),
      edge("x", "y"),
      edge("y", "x"),
    ]);

    expect(cycles.map((cycle) => cycle.features)).toEqual([
      ["a", "b", "c"],
      ["x", "y"],
    ]);
    expect(cycles[0]?.edges.map(({ from, to }) => `${from}->${to}`)).toEqual([
      "a->b",
      "b->c",
      "c->a",
    ]);
  });

  it("handles a long chain without overflowing the stack", () => {
    const length = 20_000;
    const edges = Array.from({ length }, (_, i) => edge(`f${i}`, `f${i + 1}`));
    expect(findCycles(edges)).toEqual([]);
    const cycles = findCycles([...edges, edge(`f${length}`, "f0")]);
    expect(cycles).toHaveLength(1);
    expect(cycles[0]?.features).toHaveLength(length + 1);
  });
});

describe("readFeatureSources", () => {
  /** @type {string | undefined} */
  let root;

  afterEach(() => {
    if (root !== undefined) rmSync(root, { recursive: true, force: true });
    root = undefined;
  });

  /** @param {string} relative @param {string} contents */
  const write = (relative, contents) => {
    if (root === undefined) throw new Error("fixture root not created");
    const full = path.join(root, relative);
    mkdirSync(path.dirname(full), { recursive: true });
    writeFileSync(full, contents);
  };

  it("reads nested source files and skips tests and non-source files", () => {
    root = mkdtempSync(path.join(tmpdir(), "feature-cycles-"));
    write("src/features/roster/index.ts", "a");
    write("src/features/roster/components/contacts-tab.tsx", "b");
    write("src/features/roster/components/contacts-tab.test.tsx", "test");
    write("src/features/roster/__tests__/roster-handlers.ts", "handlers");
    write("src/features/roster/README.md", "docs");
    write("src/features/center/hooks/use-center.ts", "c");
    write("src/features/stray.ts", "outside any feature");

    const files = readFeatureSources(path.join(root, "src", "features"), root);

    expect(
      files
        .map(({ feature, file: name, source }) => ({ feature, file: name, source }))
        .sort((a, b) => a.file.localeCompare(b.file)),
    ).toEqual([
      {
        feature: "center",
        file: path.join("src/features/center/hooks/use-center.ts"),
        source: "c",
      },
      {
        feature: "roster",
        file: path.join("src/features/roster/components/contacts-tab.tsx"),
        source: "b",
      },
      { feature: "roster", file: path.join("src/features/roster/index.ts"), source: "a" },
    ]);
  });
});

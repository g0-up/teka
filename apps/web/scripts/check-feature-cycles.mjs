// Fails when the import graph between features under src/features has a
// cycle. A feature depends on another when any of its non-test source files
// imports a module under `src/features/<other>`, through the `@/` alias or a
// relative path, by static import, re-export, side-effect import or dynamic
// `import()`. Module-level cycle rules miss these, because a feature cycle
// usually runs through pages and lazily imported routes rather than through a
// single chain of modules. A dynamic import whose specifier is computed at run
// time cannot be resolved and is not counted.
//   node scripts/check-feature-cycles.mjs   (from apps/web; wired into `npm run lint`)
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import ts from "typescript";

const SOURCE_EXTENSIONS = new Set([".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"]);

const FEATURE_PATH = /^src\/features\/([^/]+)(?:\/|$)/;

/**
 * Returns the feature directory a specifier imported from `fromFile` lands
 * in, or undefined when it lands outside src/features or is a package. Deep
 * paths like `@/features/x/routes` count as `x`.
 * @param {string} fromFile path relative to the web root
 * @param {string} specifier
 * @returns {string | undefined}
 */
function targetFeature(fromFile, specifier) {
  let target;
  if (specifier.startsWith("@/")) {
    target = path.posix.join("src", specifier.slice(2));
  } else if (/^\.\.?(?:\/|$)/.test(specifier)) {
    target = path.posix.join(path.posix.dirname(fromFile.split(path.sep).join("/")), specifier);
  } else {
    return undefined;
  }
  return FEATURE_PATH.exec(target)?.[1];
}

/**
 * @typedef {{ feature: string, file: string, source: string }} SourceFile
 * @typedef {{ from: string, to: string, file: string, line: number }} Edge
 * @typedef {{ features: string[], edges: Edge[] }} Cycle
 */

/**
 * Extracts every cross-feature import edge from the given files. Imports of
 * the file's own feature are not edges.
 * @param {SourceFile[]} files
 * @returns {Edge[]}
 */
export function collectEdges(files) {
  /** @type {Edge[]} */
  const edges = [];
  for (const { feature, file, source } of files) {
    // The TypeScript pre-processor reads import and export declarations and
    // `import()` calls without type checking, and skips comments and strings.
    for (const { fileName, pos } of ts.preProcessFile(source, true, true).importedFiles) {
      const to = targetFeature(file, fileName);
      if (to === undefined || to === feature) continue;
      const line = source.slice(0, pos).split("\n").length;
      edges.push({ from: feature, to, file, line });
    }
  }
  return edges;
}

/**
 * Returns the strongly connected components with more than one feature, each
 * with the edges that stay inside it. An empty result means the graph is
 * acyclic. Output is sorted so reports are stable across runs.
 * @param {Edge[]} edges
 * @returns {Cycle[]}
 */
export function findCycles(edges) {
  /** @type {Map<string, Set<string>>} */
  const adjacency = new Map();
  for (const { from, to } of edges) {
    if (!adjacency.has(from)) adjacency.set(from, new Set());
    if (!adjacency.has(to)) adjacency.set(to, new Set());
    adjacency.get(from)?.add(to);
  }

  // Tarjan's algorithm, iterative so deep graphs cannot overflow the stack.
  let nextIndex = 0;
  /** @type {Map<string, number>} */
  const index = new Map();
  /** @type {Map<string, number>} */
  const lowLink = new Map();
  /** @type {string[]} */
  const stack = [];
  const onStack = new Set();
  /** @type {string[][]} */
  const components = [];

  for (const root of [...adjacency.keys()].sort()) {
    if (index.has(root)) continue;
    /** @type {{ node: string, neighbours: string[], next: number }[]} */
    const work = [];
    const visit = (/** @type {string} */ node) => {
      index.set(node, nextIndex);
      lowLink.set(node, nextIndex);
      nextIndex += 1;
      stack.push(node);
      onStack.add(node);
      work.push({ node, neighbours: [...(adjacency.get(node) ?? [])].sort(), next: 0 });
    };
    visit(root);

    while (work.length > 0) {
      const frame = work[work.length - 1];
      if (frame === undefined) break;
      const neighbour = frame.neighbours[frame.next];
      if (neighbour !== undefined) {
        frame.next += 1;
        if (!index.has(neighbour)) {
          visit(neighbour);
        } else if (onStack.has(neighbour)) {
          lowLink.set(
            frame.node,
            Math.min(lowLink.get(frame.node) ?? 0, index.get(neighbour) ?? 0),
          );
        }
        continue;
      }

      work.pop();
      const parent = work[work.length - 1];
      if (parent !== undefined) {
        lowLink.set(
          parent.node,
          Math.min(lowLink.get(parent.node) ?? 0, lowLink.get(frame.node) ?? 0),
        );
      }
      if (lowLink.get(frame.node) === index.get(frame.node)) {
        /** @type {string[]} */
        const component = [];
        let member;
        do {
          member = stack.pop();
          if (member === undefined) break;
          onStack.delete(member);
          component.push(member);
        } while (member !== frame.node);
        components.push(component);
      }
    }
  }

  return components
    .filter((component) => component.length > 1)
    .map((component) => {
      const members = new Set(component);
      return {
        features: [...component].sort(),
        edges: edges
          .filter(({ from, to }) => members.has(from) && members.has(to))
          .sort(
            (a, b) =>
              a.from.localeCompare(b.from) ||
              a.to.localeCompare(b.to) ||
              a.file.localeCompare(b.file) ||
              a.line - b.line,
          ),
      };
    })
    .sort((a, b) => (a.features[0] ?? "").localeCompare(b.features[0] ?? ""));
}

/**
 * Reads every non-test source file under `featuresDir`, tagged with the
 * feature directory it belongs to. Paths are relative to `baseDir`.
 * @param {string} featuresDir
 * @param {string} baseDir
 * @returns {SourceFile[]}
 */
export function readFeatureSources(featuresDir, baseDir) {
  /** @type {SourceFile[]} */
  const files = [];
  /** @param {string} feature @param {string} dir */
  const walk = (feature, dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name !== "__tests__") walk(feature, full);
        continue;
      }
      if (!entry.isFile() || !SOURCE_EXTENSIONS.has(path.extname(entry.name))) continue;
      if (/\.test\.[^.]+$/.test(entry.name)) continue;
      files.push({
        feature,
        file: path.relative(baseDir, full),
        source: readFileSync(full, "utf8"),
      });
    }
  };
  for (const entry of readdirSync(featuresDir, { withFileTypes: true })) {
    if (entry.isDirectory()) walk(entry.name, path.join(featuresDir, entry.name));
  }
  return files;
}

function main() {
  const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  const featuresDir = path.join(webRoot, "src", "features");
  const cycles = findCycles(collectEdges(readFeatureSources(featuresDir, webRoot)));
  if (cycles.length === 0) {
    console.log("check-feature-cycles: no cycles between features");
    return 0;
  }
  for (const { features, edges } of cycles) {
    console.error(`Feature cycle between ${features.length} features: ${features.join(", ")}`);
    for (const { from, to, file, line } of edges) {
      console.error(`  ${from} -> ${to}  ${file}:${line}`);
    }
  }
  console.error(
    "Break each cycle so dependencies point one way: move shared code into the lower feature or a new one, and invalidate sibling caches by key prefix instead of importing their key factories.",
  );
  return 1;
}

if (process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exitCode = main();
}

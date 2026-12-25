import type { Folder, Page, Project, Query } from "../types";
import { pagePath, queryPath } from "./urls";

// The sidebar search: every word must be in the project's or the entry's
// name, title or description.

export type Search = string[]; // words in lower case; none: not searching

const matches = (words: Search, parts: (string | undefined)[]) => {
  const text = parts.join(" ").toLowerCase();
  return words.every((w) => text.includes(w));
};

export const pageHits = (p: Project, words: Search): Page[] =>
  (p.pages ?? []).filter((pg) => matches(words, [p.name, p.title, pg.id, pg.title, pg.description, "page"]));

export const queryHits = (p: Project, words: Search): Query[] =>
  p.queries.filter((q) => matches(words, [p.name, p.title, q.id, q.title, q.description]));

/** The address of the first entry that matches, from the top; "" for none. */
export function firstHit(f: Folder, words: Search): string {
  for (const p of f.projects) {
    const page = pageHits(p, words)[0], query = queryHits(p, words)[0];
    if (page) return pagePath(p.name, page.id);
    if (query) return queryPath(p.name, query.id);
  }
  for (const sub of f.folders) {
    const hit = firstHit(sub, words);
    if (hit) return hit;
  }
  return "";
}

// Edited SQL on its way from a query page's draft editor to the builder.
let waiting: { query: string; sql: string } | null = null;

export const takeToBuilder = (project: string, query: string, sql: string) => { waiting = { query: `${project}/${query}`, sql }; };

export function draftFor(project: string, query: string) {
  const sql = waiting?.query === `${project}/${query}` ? waiting.sql : null;
  waiting = null;
  return sql;
}

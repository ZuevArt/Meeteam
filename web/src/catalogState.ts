const key = "meeteam.catalog.v1";
const allowed = new Set([
  "q",
  "format",
  "tag",
  "sort",
  "currency",
  "limit",
  "offset",
  "recruiting",
  "from",
  "to",
  "freshness",
]);
type State = { applied: string; draft: string };
function clean(value: string) {
  const query = new URLSearchParams(value);
  for (const name of [...query.keys()])
    if (!allowed.has(name)) query.delete(name);
  return query.toString();
}
function read(): State | null {
  try {
    const state = JSON.parse(localStorage.getItem(key) ?? "null");
    return state &&
      typeof state.applied === "string" &&
      typeof state.draft === "string"
      ? { applied: clean(state.applied), draft: clean(state.draft) }
      : null;
  } catch {
    return null;
  }
}
function write(state: State) {
  try {
    localStorage.setItem(key, JSON.stringify(state));
  } catch {
    /* The URL still works when storage is unavailable. */
  }
}
export function restoreCatalog() {
  const stored = read();
  let applied = clean(location.search);
  if (!location.search && stored?.applied) {
    applied = stored.applied;
    history.replaceState(
      history.state,
      "",
      `/?${applied}${location.hash || "#catalog"}`,
    );
  }
  const draft = stored?.applied === applied ? stored.draft : applied;
  write({ applied, draft });
  return {
    params: new URLSearchParams(applied),
    draft: new URLSearchParams(draft),
  };
}
export function rememberCatalogForm(
  form: HTMLFormElement,
  applied: string,
  submit = false,
) {
  const query = new URLSearchParams();
  new FormData(form).forEach((value, name) => {
    if (typeof value === "string" && allowed.has(name))
      query.append(name, value);
  });
  query.delete("offset");
  write({
    applied: submit ? query.toString() : clean(applied),
    draft: query.toString(),
  });
}
export function resetCatalog() {
  try {
    localStorage.removeItem(key);
  } catch {
    /* Reset also navigates to the unfiltered URL. */
  }
}

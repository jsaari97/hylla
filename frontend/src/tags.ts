import type { Book, Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

export type TagFilter = {
  ids: string[];
  untagged: boolean;
  mode: "all" | "any";
};

export type ChangeTags = (action: () => Promise<void>) => Promise<boolean>;

export function clearTags(): TagFilter {
  return { ids: [], untagged: false, mode: "all" };
}

export function toggleTag(filter: TagFilter, id: string): TagFilter {
  const ids = filter.ids.includes(id)
    ? filter.ids.filter((value) => value !== id)
    : [...filter.ids, id];
  return ids.length ? { ...filter, ids, untagged: false } : clearTags();
}

export function matchesTags(tags: Tag[] | null, filter: TagFilter) {
  if (filter.untagged) return !tags?.length;
  if (!filter.ids.length) return true;
  const hasTag = (id: string) => tags?.some((tag) => tag.ID === id);
  return filter.mode === "all" ? filter.ids.every(hasTag) : filter.ids.some(hasTag);
}

export function countTags(items: Book[]) {
  const counts = new Map<string, number>();
  for (const book of items) {
    for (const tag of book.Tags ?? []) counts.set(tag.ID, (counts.get(tag.ID) ?? 0) + 1);
  }
  return counts;
}

export function tagChoices(tags: Tag[], initial: Set<string>, query: string) {
  const name = query.trim().toLocaleLowerCase();
  const matches = tags.filter(tag => tag.Name.toLocaleLowerCase().includes(name));
  return {
    assigned: matches.filter(tag => initial.has(tag.ID)),
    other: matches.filter(tag => !initial.has(tag.ID)),
    canCreate: !!name && !matches.some(tag => tag.Name.toLocaleLowerCase() === name),
  };
}

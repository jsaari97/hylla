import type { Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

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

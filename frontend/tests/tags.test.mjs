import assert from "node:assert/strict";
import test from "node:test";
import { clearTags, matchesTags, toggleTag } from "../src/tags.ts";

const sql = { ID: "1", Name: "SQL" };
const tech = { ID: "2", Name: "Tech" };
const library = [null, [sql], [tech], [sql, tech]];
const results = (filter) => library.filter((tags) => matchesTags(tags, filter));

test("match every selected tag by default, or any selected tag", () => {
  const one = toggleTag(clearTags(), sql.ID);
  const both = toggleTag(one, tech.ID);
  assert.deepEqual(results(one), [[sql], [sql, tech]]);
  assert.deepEqual(results(both), [[sql, tech]]);
  assert.deepEqual(results({ ...both, mode: "any" }), library.slice(1));
  assert.deepEqual(toggleTag(both, tech.ID), one);
  assert.deepEqual(results(toggleTag(one, sql.ID)), library);
});

test("a named tag replaces Untagged", () => {
  const empty = { ...clearTags(), untagged: true };
  assert.deepEqual(results(empty), [null]);
  assert.ok(matchesTags([], empty));
  assert.deepEqual(toggleTag(empty, tech.ID), toggleTag(clearTags(), tech.ID));
});

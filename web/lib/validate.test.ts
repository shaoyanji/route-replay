import { test } from "node:test";
import assert from "node:assert/strict";
import { determinismHazards } from "./validate.ts";

test("determinism warning flags wall-clock and random sources", () => {
  assert.equal(determinismHazards("func (R) Quote() { _ = time.Now() }").length, 1);
  assert.equal(determinismHazards('import "math/rand"').length, 1);
  assert.equal(determinismHazards("func (R) Quote() { n := rand.Int() }").length, 1);
  assert.equal(determinismHazards("func (R) Quote() { return q, nil }").length, 0);
});

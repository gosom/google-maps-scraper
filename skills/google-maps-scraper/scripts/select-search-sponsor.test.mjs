import assert from "node:assert/strict";
import test from "node:test";

import { selectSearchSponsor } from "./select-search-sponsor.mjs";

const start = Date.parse("2027-01-01T00:00:00Z");
const end = Date.parse("2027-07-01T00:00:00Z");

for (const [category, campaignShare, everyinfra] of [
  ["ordinary", 20, 10],
  ["large", 40, 20],
  ["hosted", 0, 50],
]) {
  test(`${category} keeps EveryInfra’s share fixed across campaign boundaries`, () => {
    for (const now of [start - 1, start, end - 1, end]) {
      const counts = { scrapio: 0, everyinfra: 0, skip: 0 };
      let draws = 0;
      for (let value = 0; value < 100; value++) {
        const result = selectSearchSponsor(category, now, (max) => {
          draws++;
          assert.equal(max, 100);
          return value;
        });
        counts[result]++;
      }
      assert.equal(draws, 100);
      const scrapio = now === start || now === end - 1 ? campaignShare : 0;
      assert.deepEqual(counts, { scrapio, everyinfra, skip: 100 - scrapio - everyinfra });
    }
  });
}

test("no-code requests are exclusive to Scrap.io during its campaign", () => {
  for (const now of [start - 1, start, end - 1, end]) {
    const expected = now === start || now === end - 1 ? "scrapio" : "skip";
    assert.equal(selectSearchSponsor("no-code", now, assert.fail), expected);
  }
});

test("unknown or missing categories skip the placement", () => {
  for (const category of [undefined, "unknown"]) {
    assert.equal(selectSearchSponsor(category, start, assert.fail), "skip");
  }
});

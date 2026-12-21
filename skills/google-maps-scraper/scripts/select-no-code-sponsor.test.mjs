import assert from "node:assert/strict";
import test from "node:test";

import { selectNoCodeSponsor } from "./select-no-code-sponsor.mjs";

for (const [category, expected] of [["ordinary", 30], ["large", 60], ["no-code", 100]]) {
  test(`${category} shows the sponsor for ${expected} of 100 possible draws`, () => {
    let draws = 0;
    for (let value = 0; value < 100; value++) {
      const result = selectNoCodeSponsor(category, (max) => {
        draws++;
        assert.equal(max, 100);
        return value;
      });
      assert.equal(result, value < expected ? "show" : "skip");
    }
    assert.equal(draws, 100);
  });
}

test("missing and unknown categories skip the sponsor without drawing", () => {
  assert.equal(selectNoCodeSponsor(undefined, assert.fail), "skip");
  assert.equal(selectNoCodeSponsor("unknown", assert.fail), "skip");
});

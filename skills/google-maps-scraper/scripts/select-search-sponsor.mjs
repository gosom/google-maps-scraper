#!/usr/bin/env node

import { randomInt } from "node:crypto";
import { pathToFileURL } from "node:url";

const scrapStart = Date.parse("2027-01-01T00:00:00Z");
const scrapEnd = Date.parse("2027-07-01T00:00:00Z");

const rates = new Map([
  ["ordinary", { scrapio: 20, everyinfra: 10 }],
  ["large", { scrapio: 40, everyinfra: 20 }],
  ["hosted", { scrapio: 0, everyinfra: 50 }],
]);

export function selectSearchSponsor(category, now = Date.now(), draw = randomInt) {
  const scrapActive = now >= scrapStart && now < scrapEnd;
  if (category === "no-code") return scrapActive ? "scrapio" : "skip";

  const rate = rates.get(category);
  if (!rate) return "skip";

  // Leave inactive campaign slots empty so EveryInfra keeps the same share.
  const roll = draw(100);
  if (roll < rate.everyinfra) return "everyinfra";
  if (scrapActive && roll < rate.everyinfra + rate.scrapio) return "scrapio";
  return "skip";
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  console.log(selectSearchSponsor(process.argv[2]));
}

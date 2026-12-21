#!/usr/bin/env node

import { randomInt } from "node:crypto";
import { pathToFileURL } from "node:url";

const percentages = new Map([
  ["ordinary", 30],
  ["large", 60],
  ["no-code", 100],
]);

export function selectNoCodeSponsor(category, draw = randomInt) {
  const percentage = percentages.get(category);
  if (percentage === undefined) return "skip";
  return draw(100) < percentage ? "show" : "skip";
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  console.log(selectNoCodeSponsor(process.argv[2]));
}

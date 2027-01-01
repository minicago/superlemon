'use strict';

// Makes the sample contest of the release.
//
// The contest file of the demo holds the results of the contestants of the
// repository. The sample of the release has no contestants, so that the
// ranking of a new contest starts empty.
//
// Usage: node scripts/make-sample.js <contest file> <target file>

const fs = require('fs');
const path = require('path');

function main() {
  const source = process.argv[2];
  const target = process.argv[3];

  if (!source || !target) {
    console.error('usage: node make-sample.js <contest file> <target file>');
    process.exit(2);
  }

  const contest = JSON.parse(fs.readFileSync(source, 'utf8'));
  delete contest.contestants;

  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, `${JSON.stringify(contest, null, 2)}\n`);

  console.log(`wrote ${target}`);
}

main();
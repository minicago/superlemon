'use strict';

const fs = require('fs');
const path = require('path');

// findContestFile looks for the Lemon contest file in a directory.
//
// The file with the extension ".cdf" is preferred, because that is the name
// the "Add Contest" dialog of the Lemon GUI offers. A file with the extension
// ".json" is used as well, because LemonLime stores the contest that way.
function findContestFile(directory) {
  let entries;
  try {
    entries = fs.readdirSync(directory);
  } catch (error) {
    return null;
  }

  const candidates = entries
    .filter((name) => !name.startsWith('.'))
    // The settings file and the definition of the contest are not contest
    // files, they hold the compilers and the tasks of the definition.
    .filter((name) => !/^(settings|contest)\.json$/i.test(name))
    .filter((name) => /\.(cdf|json)$/i.test(name))
    .sort();

  const preferred = candidates.find((name) => /^lemon-contest\.cdf$/i.test(name));
  if (preferred) {
    return path.join(directory, preferred);
  }

  const cdf = candidates.find((name) => /\.cdf$/i.test(name));
  if (cdf) {
    return path.join(directory, cdf);
  }

  const json = candidates.find((name) => /\.json$/i.test(name));
  if (json) {
    return path.join(directory, json);
  }

  return null;
}

// resolveContest turns the path that the server was started with into the
// path of the Lemon contest file.
//
// The path may be the contest file itself or the directory that holds it.
function resolveContest(input) {
  const target = path.resolve(input);

  let info;
  try {
    info = fs.statSync(target);
  } catch (error) {
    throw new Error(`the path "${target}" does not exist`);
  }

  if (info.isFile()) {
    return target;
  }

  const found = findContestFile(target);
  if (!found) {
    throw new Error(`there is no Lemon contest file (*.cdf) in "${target}"`);
  }
  return found;
}

module.exports = { findContestFile, resolveContest };
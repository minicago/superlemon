'use strict';

const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..', '..');

function resolveFromEnv(name, fallback) {
  const value = process.env[name];
  return value ? path.resolve(value) : fallback;
}

function defaultJudgeCommand() {
  const name = process.platform === 'win32' ? 'lemon-judge.exe' : 'lemon-judge';
  return path.join(root, 'bin', name);
}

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

// contestInput returns the path that the server was started with.
function contestInput(argv) {
  if (argv.length > 2 && argv[2] !== '-') {
    return argv[2];
  }
  if (process.env.LEMON_SERVER_CONTEST) {
    return process.env.LEMON_SERVER_CONTEST;
  }
  return path.join(root, 'contest');
}

const contestFile = resolveContest(contestInput(process.argv));
const contestDir = path.dirname(contestFile);

const config = {
  root,
  host: process.env.LEMON_SERVER_HOST || '0.0.0.0',
  port: Number(process.env.LEMON_SERVER_PORT || 8080),
  // The Lemon contest file. It holds the tasks, the test cases and the
  // results of the judgements.
  contestFile,
  // The directory of the contest. It holds the source, the data and the temp
  // directories, exactly like the directory of a contest of the Lemon GUI.
  contestDir,
  // The file with the compilers and the limits of the server. Lemon keeps
  // them in the user settings and not in the contest file.
  settingsFile: resolveFromEnv(
    'LEMON_SERVER_CONFIG',
    fs.existsSync(path.join(contestDir, 'settings.json'))
      ? path.join(contestDir, 'settings.json')
      : null,
  ),
  // The headless judging core of Lemon.
  judgeCommand: resolveFromEnv('LEMON_SERVER_JUDGE', defaultJudgeCommand()),
  // All server state lives inside the contest directory so that a contest
  // directory stays self contained.
  stateDir: path.join(contestDir, '.lemon-server'),
  publicDir: path.join(__dirname, '..', 'public'),
};

function ensureDirectories() {
  fs.mkdirSync(config.stateDir, { recursive: true });
  fs.mkdirSync(path.join(config.contestDir, 'source'), { recursive: true });
  fs.mkdirSync(path.join(config.contestDir, 'data'), { recursive: true });
  fs.mkdirSync(path.join(config.contestDir, 'temp'), { recursive: true });
}

module.exports = { config, ensureDirectories, findContestFile, resolveContest };

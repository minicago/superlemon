'use strict';

const fs = require('fs');
const path = require('path');

const { findContestFile, resolveContest } = require('./contestfile');

const root = path.resolve(__dirname, '..', '..');

function resolveFromEnv(name, fallback) {
  const value = process.env[name];
  return value ? path.resolve(value) : fallback;
}

function defaultJudgeCommand() {
  const name = process.platform === 'win32' ? 'lemon-judge.exe' : 'lemon-judge';
  return path.join(root, 'bin', name);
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

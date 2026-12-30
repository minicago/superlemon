'use strict';

const { config } = require('./config');
const { judgeArgs, runJudge } = require('./judge');

// readBoard reads the leaderboard of the contest.
//
// The leaderboard is built by the judging core, because the scores have to be
// computed with the same rules that the Lemon GUI uses. The judging core
// reads them from the Lemon contest file, so the board and the Lemon GUI
// always show the same ranking.
async function readBoard() {
  const result = await runJudge(judgeArgs('board', []));
  if (!result.ok) {
    throw new Error(`cannot read the leaderboard of ${config.contestFile}: ${result.error}`);
  }
  try {
    return JSON.parse(result.stdout);
  } catch (error) {
    throw new Error(`cannot parse the leaderboard of the judging core: ${error.message}`);
  }
}

// readBoardHTML reads the leaderboard of the contest as HTML.
//
// The HTML is the format of the results that the Lemon GUI exports, so the
// board of the server and the file that Lemon exports look the same. The
// details of every test point of every task are part of it.
async function readBoardHTML() {
  const result = await runJudge(judgeArgs('board-html', []));
  if (!result.ok) {
    throw new Error(`cannot read the leaderboard of ${config.contestFile}: ${result.error}`);
  }
  return result.stdout;
}

// normalizeContestFile stores the tasks that the contestants did not submit as
// judged tasks with 0 points.
//
// Without it the Lemon GUI would show the score of a contestant as "N/A" as
// soon as one of the tasks was not submitted, because Lemon keeps the score
// of an unjudged task at -1.
async function normalizeContestFile() {
  const result = await runJudge(judgeArgs('normalize', []));
  if (!result.ok) {
    console.error('[board] cannot normalize the contest file:', result.error);
    return false;
  }
  console.log(`[board] ${result.stdout}`);
  return true;
}

module.exports = { normalizeContestFile, readBoard, readBoardHTML };

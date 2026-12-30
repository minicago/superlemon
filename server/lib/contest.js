'use strict';

// loadContest reads the contest from the Lemon contest file.
//
// The judging core reads the file, so that the server and the judge always
// agree about the tasks, the test cases and the limits of the contest.
async function loadContest() {
  const { readProblems } = require('./judge');
  const data = await readProblems();

  return {
    dir: data.dir,
    file: data.file,
    title: data.title,
    problems: data.problems || [],
    fileSizeLimit: data.fileSizeLimit || 50,
  };
}

// problemSummaries returns the problems in the shape the web interface needs.
function problemSummaries(contest) {
  return (contest.problems || []).map((problem) => ({
    id: problem.id,
    title: problem.title,
    sourceFileName: problem.sourceFileName,
    sourceExtension: problem.sourceExtension,
    timeLimit: problem.timeLimit || 0,
    memoryLimit: problem.memoryLimit || 0,
    testCases: problem.testCases || 0,
    comparisonMode: problem.comparisonMode,
  }));
}

module.exports = { loadContest, problemSummaries };

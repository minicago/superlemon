#!/usr/bin/env node
// Smoke test for lemon-server: submits code, waits for the verdict and checks
// the source directory and the realtime stream.
//
// Usage: node scripts/smoke-test.js [base-url]
'use strict';

const fs = require('fs');
const path = require('path');
const { execFileSync } = require('child_process');

const base = process.argv[2] || 'http://127.0.0.1:8080';

const CORRECT = `#include <iostream>
int main() {
    int a, b;
    std::cin >> a >> b;
    std::cout << a + b << "\\n";
    return 0;
}
`;

const WRONG = `#include <iostream>
int main() {
    int a, b;
    std::cin >> a >> b;
    std::cout << a - b << "\\n";
    return 0;
}
`;

const BROKEN = `#include <iostream>
int main() { this is not valid c++ }
`;

async function post(name, problem, code) {
  const response = await fetch(`${base}/submit`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, problem, code }),
  });
  const body = await response.json();
  if (!response.ok) {
    throw new Error(`submission rejected: ${body.error}`);
  }
  return body.submission;
}

async function getJson(route) {
  const response = await fetch(`${base}${route}`);
  return response.json();
}

async function waitForResult(id, timeoutMs = 60000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const response = await fetch(`${base}/api/submissions/${id}`);
    const body = await response.json();
    const submission = body.submission;
    if (submission.status === 'finished' || submission.status === 'failed') {
      return submission;
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(`the submission ${id} was not judged in time`);
}

function check(condition, message) {
  if (!condition) {
    throw new Error(message);
  }
  console.log(`  ok   ${message}`);
}

async function main() {
  console.log(`testing ${base}`);

  const contestInfo = await getJson('/api/contest');
  check(contestInfo.ok === true, 'the contest file is read');
  check(typeof contestInfo.file === 'string' && fs.existsSync(contestInfo.file),
    `the contest file exists (${contestInfo.file})`);
  const cdfFile = contestInfo.file;
  const contestDir = path.dirname(cdfFile);

  const problems = await (await fetch(`${base}/api/problems`)).json();
  check(Array.isArray(problems.problems) && problems.problems.length > 0,
    'the contest has problems');
  console.log(`       problems: ${problems.problems.map((p) => p.id).join(', ')}`);

  const problem = problems.problems[0].id;

  console.log('submitting a correct solution');
  const accepted = await post('smoke_ok', problem, CORRECT);
  check(['queued', 'judging', 'finished'].includes(accepted.status),
    'the submission enters the queue');

  const acceptedResult = await waitForResult(accepted.id);
  check(acceptedResult.verdict.state === 'accepted',
    `the correct solution is accepted (got ${acceptedResult.verdict.label})`);
  check(acceptedResult.verdict.score > 0, 'the correct solution gets a score');

  console.log('submitting a wrong solution');
  const rejected = await post('smoke_wa', problem, WRONG);
  const rejectedResult = await waitForResult(rejected.id);
  check(rejectedResult.verdict.state === 'rejected',
    `the wrong solution is rejected (got ${rejectedResult.verdict.label})`);

  console.log('submitting a program that does not compile');
  const broken = await post('smoke_ce', problem, BROKEN);
  const brokenResult = await waitForResult(broken.id);
  check(brokenResult.verdict.state === 'compile-error',
    `the broken program is a compile error (got ${brokenResult.verdict.label})`);
  check((brokenResult.verdict.message || '').length > 0, 'the compile error has a message');

  console.log('checking the source directory');
  const sourceFile = path.join(contestDir, 'source', 'smoke_ok', `${problem}.cpp`);
  check(fs.existsSync(sourceFile), `the source was stored in ${sourceFile}`);
  check(fs.readFileSync(sourceFile, 'utf8') === CORRECT, 'the stored source is the submitted code');

  console.log('checking that the queue keeps the order');
  const batch = [];
  for (let index = 0; index < 3; index += 1) {
    batch.push(await post(`smoke_q${index}`, problem, CORRECT));
  }
  const batchResults = [];
  for (const submission of batch) {
    batchResults.push(await waitForResult(submission.id));
  }
  check(batchResults.every((item) => item.verdict.state === 'accepted'),
    'all submissions of the batch are judged');
  const started = batchResults.map((item) => new Date(item.startedAt).getTime());
  check(started[0] <= started[1] && started[1] <= started[2],
    'the queue judges the submissions in the order they arrived');

  console.log('checking the realtime stream');
  const controller = new AbortController();
  const stream = await fetch(`${base}/api/events`, { signal: controller.signal });
  const reader = stream.body.getReader();
  const decoder = new TextDecoder();
  const first = await reader.read();
  const chunk = decoder.decode(first.value);
  check(chunk.includes('event: state'), 'the event stream sends the state');
  check(chunk.includes('smoke_ok'), 'the event stream contains the submissions');
  controller.abort();

  console.log('checking the Lemon contest file');
  check(contestInfo.problems.length > 0, 'the contest file has the tasks');

  const contest = JSON.parse(fs.readFileSync(cdfFile, 'utf8'));
  check(contest.version === '1.0', 'the contest file has the version 1.0 of Lemon');
  check(typeof contest.contestTitle === 'string' && contest.contestTitle.length > 0,
    'the contest file has a title');
  check(Array.isArray(contest.tasks) && contest.tasks.length > 0,
    'the contest file has the tasks');
  check(Array.isArray(contest.contestants), 'the contest file has the contestants');
  check(contest.tasks.every((task) => typeof task.sourceFileName === 'string'
    && Array.isArray(task.testCases) && task.testCases.length > 0),
  'every task of the contest file has a source file name and test cases');

  console.log('checking that the results are written back into the contest file');
  const written = contest.contestants.find((item) => item.contestantName === 'smoke_ok');
  check(written !== undefined, 'the contestant is in the contest file');
  if (written) {
    const taskIndex = contest.tasks.findIndex((task) => task.sourceFileName === problem);
    check(written.checkJudged[taskIndex] === true, 'the task is marked as judged');
    // Lemon stores the results of a task as task -> test case -> file.
    const states = (written.result[taskIndex] || []).flat();
    check(states.length > 0, 'the results of the test cases are stored');
    check(states.every((state) => state === 0), 'the stored results are CorrectAnswer');
    const scores = (written.score[taskIndex] || []).flat();
    check(scores.length > 0 && scores.every((score) => score > 0), 'the score is stored');
    const inputFiles = (written.inputFiles[taskIndex] || []).flat();
    check(inputFiles.length > 0, 'the input files of the test cases are stored');
    check(written.sourceFile[taskIndex] === `${problem}.cpp`, 'the source file is stored');
    check(written.compileState[taskIndex] === 0, 'the compile state is stored');
    check(written.judgingTime_date > 0, 'the time of the judgement is stored');
    check(written.result.length === contest.tasks.length,
      'the contestant has one result per task');
  }

  console.log('checking the board');
  const board = await getJson('/api/board');
  check(Array.isArray(board.contestants) && board.contestants.length > 0,
    'the board has the contestants');
  check(Array.isArray(board.problems) && board.problems.length > 0,
    'the board has the tasks');

  const boardContestant = board.contestants.find((item) => item.name === 'smoke_ok');
  check(boardContestant !== undefined, 'the board has the test contestant');
  if (boardContestant) {
    const task = boardContestant.tasks.find((item) => item.id === problem);
    check(task && task.judged && task.score > 0,
      'the board has the score of the judged task');
    check(task && task.testCases.length > 0, 'the board has the test cases of the task');
    const points = task.testCases.reduce((total, group) => total + group.cases.length, 0);
    check(points > 0, `the board has the test points of the task (${points})`);
    const caseItem = task.testCases[0].cases[0];
    check(caseItem.result === 0 && caseItem.resultName === 'Correct Answer',
      'the board has the verdict of the test point');
    check(caseItem.inputFile.length > 0, 'the board has the input file of the test point');
    check(caseItem.timeUsed >= 0, 'the board has the time of the test point');

    // The task that the contestant did not submit counts as 0 points and
    // not as an invalid score.
    const other = boardContestant.tasks.find((item) => item.id !== problem);
    check(other !== undefined, 'the board has the other task of the contestant');
    if (other) {
      check(other.score === 0, `the task that was not submitted counts as 0 points (got ${other.score})`);
      check(other.judged === true, 'the task that was not submitted is judged');
    }
  }

  const boardHtml = await (await fetch(`${base}/api/board.html`)).text();
  check(boardHtml.includes('Rank List'), 'the board is the rank list of Lemon');
  check(boardHtml.includes('<th class="td-0" scope="col">Input File</th>'),
    'the board has the table of the test points');
  check(boardHtml.includes('Correct Answer'), 'the board shows the verdict of a test point');
  check(/href="#c\d+p\d+"/.test(boardHtml), 'the board links to the details of a task');
  const targets = new Set([...boardHtml.matchAll(/id="(c\d+p\d+)"/g)].map((m) => m[1]));
  const links = [...boardHtml.matchAll(/href="#(c\d+p\d+)"/g)].map((m) => m[1]);
  check(links.length > 0 && links.every((link) => targets.has(link)),
    'every link of the board points to a detail that exists');

  console.log('cleaning up the test contestants');
  const testNames = ['smoke_ok', 'smoke_wa', 'smoke_ce', 'smoke_q0', 'smoke_q1', 'smoke_q2'];
  for (const name of testNames) {
    const directory = path.join(contestDir, 'source', name);
    if (fs.existsSync(directory)) {
      fs.rmSync(directory, { recursive: true, force: true });
    }
  }
  removeFromContestFile(cdfFile, testNames);

  console.log('\nall checks passed');
}

// removeFromContestFile takes the test contestants out of the Lemon contest
// file again, so that the file of the contest stays the same after a test.
function removeFromContestFile(cdfFile, names) {
  const judge = process.env.LEMON_SERVER_JUDGE
    || path.join(__dirname, '..', 'bin', process.platform === 'win32' ? 'lemon-judge.exe' : 'lemon-judge');
  if (!fs.existsSync(judge)) {
    console.log('  note  the judging core is missing, the contest file keeps the test contestants');
    return;
  }
  try {
    execFileSync(judge, ['remove-contestant', '--contest-file', cdfFile, '--name', names.join(',')],
      { stdio: 'pipe', windowsHide: true });
  } catch (error) {
    console.log(`  note  the test contestants stay in the contest file: ${error.message}`);
  }
}

main().catch((error) => {
  console.error(`\nFAILED: ${error.message}`);
  process.exit(1);
});

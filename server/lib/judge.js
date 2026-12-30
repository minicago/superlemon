'use strict';

const { execFile } = require('child_process');

const { config } = require('./config');

// judgeArgs builds the arguments that tell the judging core where the
// contest is. The contest is read from the Lemon contest file, the compilers
// and the limits come from the settings file.
function judgeArgs(command, extra) {
  const args = [command, '--contest-file', config.contestFile];
  if (config.settingsFile) {
    args.push('--config', config.settingsFile);
  }
  return args.concat(extra);
}

// runJudge runs the judging core and resolves with its output.
function runJudge(args) {
  return new Promise((resolve) => {
    execFile(
      config.judgeCommand,
      args,
      { maxBuffer: 8 * 1024 * 1024, windowsHide: true },
      (error, stdout, stderr) => {
        const text = (stdout || '').trim();
        const details = (stderr || '').trim()
          || (error && error.message)
          || 'the judge produced no output';
        resolve({ ok: !error, stdout: text, error: details });
      },
    );
  });
}

// readProblems reads the contest from the Lemon contest file.
async function readProblems() {
  const result = await runJudge(judgeArgs('problems'));
  if (!result.ok) {
    throw new Error(`cannot read the contest file ${config.contestFile}: ${result.error}`);
  }
  try {
    return JSON.parse(result.stdout);
  } catch (error) {
    throw new Error(`cannot parse the problems of the judging core: ${error.message}`);
  }
}

// judgeSubmission runs the headless judging core for one submission and
// resolves with the verdict.
//
// The result of the judgement is written back into the Lemon contest file, so
// that the results of the server are the results of the contest that the
// Lemon GUI shows.
async function judgeSubmission({ contestant, problem }) {
  const result = await runJudge(
    judgeArgs('judge', ['--contestant', contestant, '--problem', problem, '--write-back']),
  );

  const text = result.stdout;
  if (text) {
    try {
      return { ok: true, result: JSON.parse(text) };
    } catch (parseError) {
      return {
        ok: false,
        error: `cannot parse the verdict of the judge: ${parseError.message}`,
      };
    }
  }

  return { ok: false, error: result.error };
}

module.exports = { judgeSubmission, readProblems, runJudge, judgeArgs };

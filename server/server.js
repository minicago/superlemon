'use strict';

const fs = require('fs');
const http = require('http');
const path = require('path');
const { URL } = require('url');

const { config, ensureDirectories } = require('./lib/config');
const { createAccess } = require('./lib/access');
const { normalizeContestFile, readBoard, readBoardHTML } = require('./lib/board');
const { loadContest, problemSummaries } = require('./lib/contest');
const { Store } = require('./lib/store');
const { JudgeQueue } = require('./lib/queue');

ensureDirectories();

// The contest is read from the Lemon contest file. The file is the only
// source of the tasks, the test cases and the results.
let contest = null;
let store = null;
let queue = null;

// The leaderboard is cached, because building it starts the judging core.
let board = null;
let boardTime = 0;

// The leaderboard as HTML, in the format of the results that Lemon exports.
let boardHTML = null;
let boardHTMLTime = 0;

// Every browser that watches the result page is connected to this set.
const listeners = new Set();

// The access control of the contest mode. Without a password the results of
// the contest stay open, exactly like before.
const access = createAccess({
  enabled: config.contestMode,
  password: config.contestPassword,
  hours: config.contestSessionHours,
});

// verdictOf turns a submission into the information the web interface shows.
function verdictOf(submission) {
  if (submission.status === 'queued') {
    return { state: 'queued', label: 'Waiting in queue' };
  }
  if (submission.status === 'judging') {
    return { state: 'judging', label: 'Judging' };
  }
  if (submission.status === 'failed') {
    return { state: 'failed', label: 'Failed', message: submission.error || '' };
  }

  const result = submission.result || {};
  if (result.compileState !== undefined && result.compileState !== 0) {
    return {
      state: 'compile-error',
      label: result.compileStateName || 'Compile error',
      message: result.compileMessage || '',
    };
  }

  const cases = (result.cases || []).map((item) => ({
    inputFile: item.inputFile,
    outputFile: item.outputFile,
    result: item.result,
    resultName: item.resultName,
    message: item.message,
    score: item.score,
    timeUsed: item.timeUsed,
    memoryUsed: item.memoryUsed,
  }));

  return {
    state: result.result === 0 ? 'accepted' : 'rejected',
    label: result.resultName || 'Unknown',
    message: result.message || '',
    score: result.score || 0,
    cases,
  };
}

function publicSubmission(submission) {
  return {
    id: submission.id,
    name: submission.name,
    problem: submission.problem,
    problemTitle: submission.problemTitle || submission.problem,
    sourceFile: submission.sourceFile,
    submittedAt: submission.submittedAt,
    startedAt: submission.startedAt || null,
    finishedAt: submission.finishedAt || null,
    status: submission.status,
    verdict: verdictOf(submission),
  };
}

function snapshot() {
  return {
    contest: { title: contest.title },
    problems: problemSummaries(contest),
    submissions: store.list().map(publicSubmission),
    queue: queue.status,
    updatedAt: new Date().toISOString(),
  };
}

function broadcast() {
  if (listeners.size === 0) {
    return;
  }
  const payload = `event: state\ndata: ${JSON.stringify(snapshot())}\n\n`;
  for (const response of listeners) {
    response.write(payload);
  }
}

// currentBoard returns the leaderboard of the contest. It is built again
// when a judgement changed the contest file.
async function currentBoard() {
  const now = Date.now();
  if (!board || now - boardTime > 2000) {
    board = await readBoard();
    boardTime = now;
  }
  return board;
}

// currentBoardHTML returns the leaderboard of the contest as HTML.
async function currentBoardHTML() {
  const now = Date.now();
  if (!boardHTML || now - boardHTMLTime > 2000) {
    boardHTML = await readBoardHTML();
    boardHTMLTime = now;
  }
  return boardHTML;
}

function sendJSON(response, status, body) {
  const text = JSON.stringify(body);
  response.writeHead(status, {
    'Content-Type': 'application/json; charset=utf-8',
    'Content-Length': Buffer.byteLength(text),
    'Cache-Control': 'no-store',
  });
  response.end(text);
}

function sendHTML(response, file, status = 200) {
  const path_ = path.join(config.publicDir, file);
  fs.readFile(path_, (error, data) => {
    if (error) {
      response.writeHead(500, { 'Content-Type': 'text/plain; charset=utf-8' });
      response.end('cannot read ' + file);
      return;
    }
    response.writeHead(status, {
      'Content-Type': 'text/html; charset=utf-8',
      'Content-Length': data.length,
      'Cache-Control': 'no-store',
    });
    response.end(data);
  });
}

const staticTypes = {
  '.html': 'text/html; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.svg': 'image/svg+xml',
};

function sendStatic(response, file) {
  const extension = path.extname(file).toLowerCase();
  const contentType = staticTypes[extension];
  if (!contentType) {
    response.writeHead(404).end('not found');
    return;
  }
  const target = path.join(config.publicDir, file);
  fs.readFile(target, (error, data) => {
    if (error) {
      response.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
      response.end('not found');
      return;
    }
    response.writeHead(200, { 'Content-Type': contentType, 'Cache-Control': 'no-store' });
    response.end(data);
  });
}

// escapeHTML escapes the text that is put into a page.
function escapeHTML(text) {
  return String(text === undefined || text === null ? '' : text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

// sendTemplate sends a page of the interface with the values of the
// template replaced.
function sendTemplate(response, file, values, status = 200) {
  const target = path.join(config.publicDir, file);
  fs.readFile(target, 'utf8', (error, text) => {
    if (error) {
      response.writeHead(500, { 'Content-Type': 'text/plain; charset=utf-8' });
      response.end('cannot read ' + file);
      return;
    }

    // The values are put into the page in one pass, so that a value that
    // holds a placeholder is not replaced a second time.
    const html = text.replace(/\{\{([A-Z_]+)\}\}/g, (match, key) => {
      const value = (values || {})[key];
      return value === undefined || value === null ? '' : String(value);
    });

    response.writeHead(status, {
      'Content-Type': 'text/html; charset=utf-8',
      'Content-Length': Buffer.byteLength(html),
      'Cache-Control': 'no-store',
    });
    response.end(html);
  });
}

// needsPassword tells whether a route shows the results of the contest.
//
// The board, the results and the interfaces that read them are protected by
// the password of the contest when the contest mode is on.
function needsPassword(route) {
  if (route === '/result' || route === '/board') {
    return true;
  }
  if (route.startsWith('/api/submissions/')) {
    return true;
  }
  return route === '/api/state' || route === '/api/events'
    || route === '/api/board' || route === '/api/board.html';
}

// safeNext returns the page the browser goes to after the password was
// typed. Only a page of the server is allowed, so that the unlock cannot be
// used to send a browser to another site.
function safeNext(value) {
  const next = String(value === undefined || value === null ? '' : value).trim();
  if (!next.startsWith('/') || next.startsWith('//')) {
    return '/board';
  }
  if (/[\r\n]/.test(next)) {
    return '/board';
  }
  return next;
}

// parseForm reads the fields of a form or of a JSON body.
function parseForm(body, contentType) {
  if (contentType.includes('application/json')) {
    try {
      const data = JSON.parse(body);
      return data && typeof data === 'object' ? data : {};
    } catch (error) {
      return {};
    }
  }

  const result = {};
  for (const [key, item] of new URLSearchParams(body)) {
    result[key] = item;
  }
  return result;
}

// readBody reads a request body with a size limit.
function readBody(request, limit) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    request.on('data', (chunk) => {
      size += chunk.length;
      if (size > limit) {
        reject(new Error('the request body is too large'));
        request.destroy();
        return;
      }
      chunks.push(chunk);
    });
    request.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
    request.on('error', reject);
  });
}

// NAME_PATTERN accepts the names that can be used as a directory below the
// source directory.
const NAME_PATTERN = /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$/;

function handleSubmission(body, contentType) {
  let name;
  let problem;
  let code;

  if (contentType.includes('application/json')) {
    let parsed;
    try {
      parsed = JSON.parse(body);
    } catch (error) {
      return { ok: false, status: 400, error: 'cannot parse the request body' };
    }
    name = parsed.name;
    problem = parsed.problem;
    code = parsed.code;
  } else {
    const parameters = new URLSearchParams(body);
    name = parameters.get('name');
    problem = parameters.get('problem');
    code = parameters.get('code');
  }

  name = (name || '').trim();
  problem = (problem || '').trim();

  if (!name) {
    return { ok: false, status: 400, error: 'please enter your name' };
  }
  if (!NAME_PATTERN.test(name)) {
    return {
      ok: false,
      status: 400,
      error: 'the name may only contain letters, digits, "_", "-" and "." and has to start with a letter, a digit or "_"',
    };
  }

  const task = contest.problems.find((item) => item.id === problem);
  if (!task) {
    return { ok: false, status: 400, error: `unknown problem "${problem}"` };
  }

  if (typeof code !== 'string' || code.trim() === '') {
    return { ok: false, status: 400, error: 'the source code is empty' };
  }

  const limit = contest.fileSizeLimit * 1024;
  if (Buffer.byteLength(code, 'utf8') > limit) {
    return {
      ok: false,
      status: 400,
      error: `the source code is larger than the limit of ${contest.fileSizeLimit} KB`,
    };
  }

  const sourceFile = `${task.sourceFileName}.${task.sourceExtension}`;
  const directory = path.join(contest.dir, 'source', name);
  fs.mkdirSync(directory, { recursive: true });
  fs.writeFileSync(path.join(directory, sourceFile), code, 'utf8');

  const submission = store.addSubmission(
    { name, problem: task.id, problemTitle: task.title, sourceFile },
    code,
  );
  queue.enqueue(submission);

  return { ok: true, submission: publicSubmission(submission) };
}

function handleEvents(request, response) {
  response.writeHead(200, {
    'Content-Type': 'text/event-stream; charset=utf-8',
    'Cache-Control': 'no-cache, no-transform',
    Connection: 'keep-alive',
    'X-Accel-Buffering': 'no',
  });
  response.write(`event: state\ndata: ${JSON.stringify(snapshot())}\n\n`);
  listeners.add(response);

  const keepAlive = setInterval(() => response.write(': ping\n\n'), 15000);

  request.on('close', () => {
    clearInterval(keepAlive);
    listeners.delete(response);
  });
}

const server = http.createServer(async (request, response) => {
  const url = new URL(request.url, `http://${request.headers.host || 'localhost'}`);
  const route = url.pathname;

  try {
    // The board and the results of the judgements are protected by the
    // password of the contest when the contest mode is on.
    if (access.enabled && needsPassword(route) && !access.unlocked(request)) {
      if (route.startsWith('/api/')) {
        sendJSON(response, 401, {
          ok: false,
          locked: true,
          error: 'the contest needs the password',
        });
        return;
      }

      const next = encodeURIComponent(route + url.search);
      response.writeHead(302, {
        Location: '/unlock?next=' + next,
        'Cache-Control': 'no-store',
      });
      response.end();
      return;
    }

    if (route === '/' || route === '/index.html') {
      sendHTML(response, 'index.html');
      return;
    }
    if (route === '/submit' && request.method === 'GET') {
      sendHTML(response, 'submit.html');
      return;
    }
    if (route === '/result' && request.method === 'GET') {
      sendHTML(response, 'result.html');
      return;
    }
    if (route === '/board' && request.method === 'GET') {
      sendHTML(response, 'board.html');
      return;
    }
    if (route === '/unlock' && request.method === 'GET') {
      // The page that asks for the password of the contest.
      const next = safeNext(url.searchParams.get('next'));

      if (!access.enabled || access.unlocked(request)) {
        response.writeHead(302, { Location: next, 'Cache-Control': 'no-store' });
        response.end();
        return;
      }

      sendTemplate(response, 'unlock.html', {
        TITLE: escapeHTML(contest.title),
        NEXT: escapeHTML(next),
        ERROR: '',
      });
      return;
    }
    if (route === '/unlock' && request.method === 'POST') {
      // The password is checked and the browser gets a cookie that holds
      // the signature of the password.
      const contentType = request.headers['content-type'] || 'application/x-www-form-urlencoded';
      const body = await readBody(request, 64 * 1024);
      const parameters = parseForm(body, contentType);
      const next = safeNext(parameters.next);

      if (!access.enabled) {
        response.writeHead(303, { Location: next });
        response.end();
        return;
      }

      if (access.check(parameters.password || '')) {
        response.writeHead(303, {
          Location: next,
          'Set-Cookie': access.cookie(),
          'Cache-Control': 'no-store',
        });
        response.end();
        return;
      }

      sendTemplate(response, 'unlock.html', {
        TITLE: escapeHTML(contest.title),
        NEXT: escapeHTML(next),
        ERROR: 'The password is wrong.',
      }, 401);
      return;
    }
    if (route === '/lock' && request.method === 'POST') {
      // The browser is locked again.
      response.writeHead(303, {
        Location: '/',
        'Set-Cookie': access.clearCookie(),
        'Cache-Control': 'no-store',
      });
      response.end();
      return;
    }
    if (route === '/submit' && request.method === 'POST') {
      const contentType = request.headers['content-type'] || 'application/x-www-form-urlencoded';
      const limit = contest.fileSizeLimit * 1024 + 64 * 1024;
      const body = await readBody(request, limit);
      const answer = handleSubmission(body, contentType);

      if (!answer.ok) {
        if (contentType.includes('application/json')) {
          sendJSON(response, answer.status, { ok: false, error: answer.error });
        } else {
          response.writeHead(answer.status, { 'Content-Type': 'text/plain; charset=utf-8' });
          response.end(answer.error);
        }
        return;
      }

      if (contentType.includes('application/json')) {
        sendJSON(response, 202, { ok: true, submission: answer.submission });
        return;
      }
      response.writeHead(303, { Location: `/result?submitted=${answer.submission.id}` });
      response.end();
      return;
    }
    if (route === '/api/problems') {
      sendJSON(response, 200, {
        title: contest.title,
        problems: problemSummaries(contest),
        contestMode: access.enabled,
      });
      return;
    }
    if (route === '/api/state') {
      sendJSON(response, 200, snapshot());
      return;
    }
    if (route === '/api/events') {
      handleEvents(request, response);
      return;
    }
    if (route === '/api/contest') {
      // The Lemon contest file and the tasks that were read from it.
      sendJSON(response, 200, {
        ok: true,
        file: config.contestFile,
        title: contest.title,
        problems: problemSummaries(contest),
        contestMode: access.enabled,
      });
      return;
    }
    if (route === '/api/board') {
      // The leaderboard of the contest, read from the Lemon contest file.
      sendJSON(response, 200, await currentBoard());
      return;
    }
    if (route === '/api/board.html') {
      // The leaderboard of the contest in the format of the results that
      // the Lemon GUI exports.
      const html = await currentBoardHTML();
      response.writeHead(200, {
        'Content-Type': 'text/html; charset=utf-8',
        'Content-Length': Buffer.byteLength(html),
        'Cache-Control': 'no-store',
      });
      response.end(html);
      return;
    }
    if (route.startsWith('/api/submissions/')) {
      const id = decodeURIComponent(route.slice('/api/submissions/'.length));
      const submission = store.find(id);
      if (!submission) {
        sendJSON(response, 404, { ok: false, error: 'unknown submission' });
        return;
      }
      sendJSON(response, 200, {
        ok: true,
        submission: publicSubmission(submission),
        code: store.sourceCode(id),
      });
      return;
    }
    if (route === '/style.css' || route === '/lemon.css' || route === '/submit.js'
      || route === '/result.js' || route === '/board.js') {
      sendStatic(response, route.slice(1));
      return;
    }

    sendJSON(response, 404, { ok: false, error: 'not found' });
  } catch (error) {
    sendJSON(response, 500, { ok: false, error: error.message });
  }
});

// start reads the contest from the Lemon contest file and starts the server.
async function start() {
  // The contest mode without a password would show the results of the
  // contest to everybody, so the server refuses to start.
  if (config.contestMode && !config.contestPassword) {
    throw new Error(
      'the contest mode is on, but no password is set: put "contestPassword" '
      + 'into the settings file of the contest or set LEMON_SERVER_PASSWORD',
    );
  }

  // The tasks that the contestants did not submit are stored as judged tasks
  // with 0 points, so that the Lemon GUI shows the same ranking as the board
  // of the server.
  await normalizeContestFile();
  contest = await loadContest();
  store = new Store(config.stateDir);
  queue = new JudgeQueue({ store, contest });
  queue.on('update', () => {
    board = null;
    boardHTML = null;
    broadcast();
  });

  return new Promise((resolve) => {
    server.listen(config.port, config.host, () => {
      console.log(`lemon-server is listening on http://${config.host}:${config.port}`);
      console.log(`  contest: ${contest.title}`);
      console.log(`  cdf:     ${config.contestFile}`);
      console.log(`  dir:     ${config.contestDir}`);
      console.log(`  judge:   ${config.judgeCommand}`);
      console.log(`  mode:    ${access.enabled ? 'contest, the board and the results need the password' : 'open'}`);
      resolve(server);
    });
  });
}

start().catch((error) => {
  console.error(`lemon-server failed to start: ${error.message}`);
  process.exit(1);
});

module.exports = { server, start };

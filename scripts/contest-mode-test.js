#!/usr/bin/env node
'use strict';

// Test for the contest mode.
//
// The board and the results of the judgements are protected by the password
// of the contest. The submission stays open, so that the contestants can
// send their code while the results are hidden.
//
// The password is given to the command "superlemon" with --password. The
// settings file of the contest can hold it as well.
//
// Usage: node scripts/contest-mode-test.js

const assert = require('assert');
const fs = require('fs');
const net = require('net');
const os = require('os');
const path = require('path');
const { spawn } = require('child_process');

const root = path.resolve(__dirname, '..');
const demoContest = path.join(root, 'contest');
const password = 'let-me-in';

// freePort returns a port that nothing listens on.
function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

// copyTree copies a directory with all the files in it.
function copyTree(from, to) {
  fs.mkdirSync(to, { recursive: true });

  for (const entry of fs.readdirSync(from, { withFileTypes: true })) {
    const source = path.join(from, entry.name);
    const target = path.join(to, entry.name);

    if (entry.isDirectory()) {
      copyTree(source, target);
      continue;
    }
    fs.copyFileSync(source, target);
  }
}

// makeContest copies the demo contest into a directory.
//
// With the mode the settings file of the contest holds the password, without
// it the password can only come from the command.
function makeContest(directory, mode) {
  fs.mkdirSync(directory, { recursive: true });

  fs.copyFileSync(
    path.join(demoContest, 'lemon-contest.cdf'),
    path.join(directory, 'lemon-contest.cdf'),
  );
  copyTree(path.join(demoContest, 'data'), path.join(directory, 'data'));

  const settings = JSON.parse(
    fs.readFileSync(path.join(demoContest, 'settings.json'), 'utf8'),
  );
  if (mode) {
    settings.contestMode = true;
    settings.contestPassword = password;
  }
  fs.writeFileSync(
    path.join(directory, 'settings.json'),
    JSON.stringify(settings, null, 2),
    'utf8',
  );

  return directory;
}

// startServer starts a server and waits until it listens.
//
// With the launcher the server is started by the command "superlemon", so
// that the arguments of the command are tested as well.
function startServer(directory, port, options = {}) {
  const launcher = options.launcher === true;
  const args = launcher
    ? [
      path.join(root, 'server', 'launch.js'),
      '--dir', directory,
      '--port', String(port),
      '--host', '127.0.0.1',
      ...(options.args || []),
    ]
    : [path.join(root, 'server', 'server.js'), path.join(directory, 'lemon-contest.cdf')];

  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, args, {
      cwd: root,
      env: {
        ...process.env,
        LEMON_SERVER_HOST: '127.0.0.1',
        LEMON_SERVER_PORT: String(port),
        ...(options.environment || {}),
      },
      stdio: ['ignore', 'pipe', 'pipe'],
    });

    let output = '';
    const timer = setTimeout(() => {
      reject(new Error(`the server did not start:\n${output}`));
    }, 30000);

    child.stdout.on('data', (chunk) => {
      output += chunk.toString();
      if (output.includes('is listening on')) {
        clearTimeout(timer);
        resolve(child);
      }
    });
    child.stderr.on('data', (chunk) => {
      output += chunk.toString();
    });
    child.on('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`the server stopped with the code ${code}:\n${output}`));
    });
  });
}

// stop stops a server.
function stop(child) {
  return new Promise((resolve) => {
    if (!child || child.exitCode !== null) {
      resolve();
      return;
    }
    child.on('exit', () => resolve());
    child.kill();
  });
}

// form sends a form to the server.
function form(base, route, fields) {
  return fetch(base + route, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams(fields),
    redirect: 'manual',
  });
}

// checkLocked tests the pages and the interfaces of the results.
async function checkLocked(base) {
  // The pages of the board and of the results go to the page of the
  // password.
  for (const route of ['/board', '/result']) {
    const response = await fetch(base + route, { redirect: 'manual' });
    assert.strictEqual(response.status, 302, route);
    const location = response.headers.get('location');
    assert.ok(location.startsWith('/unlock?next='), route + ' -> ' + location);
    assert.ok(!location.includes(password), 'the password is not in the url');
  }

  // The interfaces of the results are closed.
  for (const route of ['/api/state', '/api/board', '/api/board.html', '/api/events']) {
    const response = await fetch(base + route);
    assert.strictEqual(response.status, 401, route);
    const body = await response.json();
    assert.strictEqual(body.locked, true, route);
  }

  // The submission stays open.
  for (const route of ['/', '/submit', '/api/problems']) {
    const response = await fetch(base + route);
    assert.strictEqual(response.status, 200, route);
  }
}

// checkUnlock tests the page of the password.
async function checkUnlock(base) {
  // The page of the password is shown.
  const page = await fetch(base + '/unlock?next=%2Fboard');
  assert.strictEqual(page.status, 200);
  const html = await page.text();
  assert.ok(html.includes('name="password"'), 'the page asks for the password');

  // The wrong password does not unlock the browser.
  const wrong = await form(base, '/unlock', { password: 'wrong', next: '/board' });
  assert.strictEqual(wrong.status, 401);
  assert.ok(!wrong.headers.get('set-cookie'), 'no cookie for a wrong password');

  // The right password unlocks the browser.
  const right = await form(base, '/unlock', { password, next: '/board' });
  assert.strictEqual(right.status, 303);
  assert.strictEqual(right.headers.get('location'), '/board');
  const cookie = right.headers.get('set-cookie').split(';')[0];
  assert.ok(cookie.startsWith('superlemon_access='), cookie);

  return cookie;
}

// checkUnlocked tests the pages and the interfaces behind the password.
async function checkUnlocked(base, cookie) {
  const headers = { Cookie: cookie };

  for (const route of ['/board', '/result']) {
    const response = await fetch(base + route, { headers });
    assert.strictEqual(response.status, 200, route);
  }

  const state = await fetch(base + '/api/state', { headers });
  assert.strictEqual(state.status, 200);
  const body = await state.json();
  assert.ok(Array.isArray(body.submissions), 'the state holds the submissions');

  const board = await fetch(base + '/api/board', { headers });
  assert.strictEqual(board.status, 200);
  const ranking = await board.json();
  assert.ok(Array.isArray(ranking.contestants), 'the board holds the contestants');

  const html = await fetch(base + '/api/board.html', { headers });
  assert.strictEqual(html.status, 200);
  assert.ok((await html.text()).length > 0, 'the board is not empty');

  // The stream of the events works with the cookie.
  const events = await fetch(base + '/api/events', { headers });
  assert.strictEqual(events.status, 200);
  const reader = events.body.getReader();
  const chunk = await reader.read();
  const text = new TextDecoder().decode(chunk.value);
  assert.ok(text.includes('event: state'), text.slice(0, 40));
  await reader.cancel();

  // The browser can be locked again.
  const lock = await fetch(base + '/lock', { method: 'POST', headers, redirect: 'manual' });
  assert.strictEqual(lock.status, 303);
  const after = await fetch(base + '/board', {
    headers: { Cookie: 'superlemon_access=' },
    redirect: 'manual',
  });
  assert.strictEqual(after.status, 302, 'the browser is locked again');
}

async function main() {
  const withMode = fs.mkdtempSync(path.join(os.tmpdir(), 'superlemon-mode-'));
  const withoutMode = fs.mkdtempSync(path.join(os.tmpdir(), 'superlemon-open-'));
  let child = null;

  try {
    // The settings file of the contest holds the password.
    makeContest(withMode, true);
    const port = await freePort();
    child = await startServer(withMode, port);
    const base = `http://127.0.0.1:${port}`;

    console.log('the board and the results are locked');
    await checkLocked(base);

    console.log('the password unlocks the browser');
    const cookie = await checkUnlock(base);

    console.log('the board and the results are open');
    await checkUnlocked(base, cookie);

    // The password cannot send a browser to another site.
    const evil = await form(base, '/unlock', {
      password,
      next: 'https://example.com/',
    });
    assert.strictEqual(evil.status, 303);
    assert.strictEqual(evil.headers.get('location'), '/board');

    await stop(child);
    child = null;

    // The command "superlemon --password" holds the password.
    makeContest(withoutMode, false);
    const second = await freePort();
    child = await startServer(withoutMode, second, {
      launcher: true,
      args: ['--password', password],
    });
    const withPassword = `http://127.0.0.1:${second}`;

    console.log('the password of the command locks the board');
    await checkLocked(withPassword);

    const commandCookie = await checkUnlock(withPassword);
    await checkUnlocked(withPassword, commandCookie);

    await stop(child);
    child = null;

    // Without the password the results stay open.
    const third = await freePort();
    child = await startServer(withoutMode, third, { launcher: true });
    const open = await fetch(`http://127.0.0.1:${third}/board`, { redirect: 'manual' });
    assert.strictEqual(open.status, 200, 'the board is open without a password');

    console.log('contest mode: all checks passed');
  } finally {
    await stop(child);
    fs.rmSync(withMode, { recursive: true, force: true });
    fs.rmSync(withoutMode, { recursive: true, force: true });
  }
}

main().catch((error) => {
  console.error('contest mode: FAILED');
  console.error(error.message);
  process.exit(1);
});

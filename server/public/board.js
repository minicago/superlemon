'use strict';

// The board shows the leaderboard of the contest in the format of the results
// that the Lemon GUI exports. The HTML is built by the judging core, so the
// ranking, the scores and the details of the test points are the ones of the
// Lemon GUI.

const container = document.getElementById('lemon-export');
const dot = document.getElementById('dot');
const statusText = document.getElementById('status-text');
const contestFile = document.getElementById('contest-file');

let loading = false;

function escapeHTML(text) {
  return String(text === undefined || text === null ? '' : text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

// load reads the board of the contest and puts it on the page.
//
// The page is not reloaded, only the board is replaced, so that the reader
// keeps the place where the results are looked at.
function load() {
  if (loading) {
    return;
  }
  loading = true;

  const scroll = window.scrollY;

  fetch('/api/board.html', { cache: 'no-store' })
    .then((response) => {
      if (!response.ok) {
        throw new Error(`the board cannot be read (${response.status})`);
      }
      return response.text();
    })
    .then((html) => {
      container.innerHTML = html;
      window.scrollTo(0, scroll);
    })
    .catch((error) => {
      container.innerHTML = `<p class="board-error">${escapeHTML(error.message)}</p>`;
    })
    .then(() => {
      loading = false;
    });
}

// showContestFile tells where the results come from.
function showContestFile() {
  fetch('/api/contest', { cache: 'no-store' })
    .then((response) => response.json())
    .then((contest) => {
      if (contest && contest.file) {
        contestFile.textContent = `Contest file: ${contest.file}`;
      }
    })
    .catch(() => {
      contestFile.textContent = '';
    });
}

// connect watches the server for new results.
function connect() {
  const source = new EventSource('/api/events');

  source.addEventListener('state', () => {
    dot.className = 'dot live';
    statusText.textContent = 'Live';
    // A judgement changed the contest file, so the board has to be read
    // again.
    load();
  });

  source.addEventListener('error', () => {
    dot.className = 'dot off';
    statusText.textContent = 'Connection lost, retrying…';
  });

  source.addEventListener('open', () => {
    dot.className = 'dot live';
    statusText.textContent = 'Live';
  });
}

load();
showContestFile();
connect();
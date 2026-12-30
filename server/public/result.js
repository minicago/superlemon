'use strict';

const dot = document.getElementById('dot');
const statusText = document.getElementById('status-text');
const queueText = document.getElementById('queue-text');
const notice = document.getElementById('notice');
const body = document.querySelector('#result-table tbody');

const state = {
  submissions: [],
  expanded: new Set(),
};

function escapeHTML(text) {
  return String(text === undefined || text === null ? '' : text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function formatTime(iso) {
  if (!iso) {
    return '—';
  }
  const date = new Date(iso);
  const pad = (value) => String(value).padStart(2, '0');
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

function aggregate(cases) {
  if (!cases || !cases.length) {
    return { time: 0, memory: 0 };
  }
  let time = 0;
  let memory = 0;
  for (const item of cases) {
    time += item.timeUsed || 0;
    memory = Math.max(memory, item.memoryUsed || 0);
  }
  return { time, memory };
}

function badgeClass(verdict) {
  if (!verdict) {
    return 'queued';
  }
  if (verdict.state === 'accepted') {
    return 'accepted';
  }
  if (verdict.state === 'queued' || verdict.state === 'judging') {
    return verdict.state;
  }
  return 'rejected';
}

function detailRow(submission) {
  const verdict = submission.verdict || {};
  const parts = [];

  if (verdict.message) {
    parts.push(`<pre class="output">${escapeHTML(verdict.message)}</pre>`);
  }

  if (verdict.cases && verdict.cases.length) {
    parts.push(`<table><thead><tr>
      <th>Input</th><th>Verdict</th><th>Score</th><th>Time</th><th>Memory</th><th>Message</th>
    </tr></thead><tbody>${verdict.cases.map((item) => `
      <tr>
        <td class="mono">${escapeHTML(item.inputFile)}</td>
        <td class="mono">${escapeHTML(item.resultName)}</td>
        <td class="mono">${item.score}</td>
        <td class="mono">${item.timeUsed} ms</td>
        <td class="mono">${item.memoryUsed} KB</td>
        <td class="mono">${escapeHTML(item.message)}</td>
      </tr>`).join('')}</tbody></table>`);
  }

  if (!parts.length) {
    parts.push('<div class="empty">No details yet.</div>');
  }

  return `<tr><td colspan="8" style="background:var(--panel-2)">${parts.join('')}</td></tr>`;
}

function render() {
  const submissions = state.submissions.slice().reverse();

  if (!submissions.length) {
    body.innerHTML = '<tr><td colspan="8" class="empty">No submission yet. <a href="/submit">Submit your code</a>.</td></tr>';
    return;
  }

  body.innerHTML = submissions.map((submission) => {
    const verdict = submission.verdict || {};
    const usage = aggregate(verdict.cases);
    const expanded = state.expanded.has(submission.id);

    const row = `<tr data-id="${escapeHTML(submission.id)}" style="cursor:pointer">
      <td class="mono">${escapeHTML(submission.id)}</td>
      <td>${escapeHTML(submission.name)}</td>
      <td class="mono">${escapeHTML(submission.problem)}</td>
      <td><span class="badge ${badgeClass(verdict)}">${escapeHTML(verdict.label || 'Unknown')}</span></td>
      <td class="mono">${verdict.score === undefined ? '—' : verdict.score}</td>
      <td class="mono">${usage.time ? `${usage.time} ms` : '—'}</td>
      <td class="mono">${usage.memory ? `${usage.memory} KB` : '—'}</td>
      <td class="mono">${formatTime(submission.submittedAt)}</td>
    </tr>`;

    return expanded ? row + detailRow(submission) : row;
  }).join('');
}

body.addEventListener('click', (event) => {
  const row = event.target.closest('tr[data-id]');
  if (!row) {
    return;
  }
  const id = row.getAttribute('data-id');
  if (state.expanded.has(id)) {
    state.expanded.delete(id);
  } else {
    state.expanded.add(id);
  }
  render();
});

function applyState(data) {
  state.submissions = data.submissions || [];

  const queue = data.queue || {};
  const waiting = queue.pending || 0;
  queueText.textContent = waiting ? `${waiting} waiting` : 'Queue empty';

  render();

  const submitted = new URLSearchParams(location.search).get('submitted');
  if (submitted && !notice.dataset.shown) {
    notice.dataset.shown = '1';
    const submission = state.submissions.find((item) => item.id === submitted);
    if (submission) {
      notice.innerHTML = `<div class="notice ok"><strong>Submission ${escapeHTML(submission.id)} was received.</strong></div>`;
      state.expanded.add(submitted);
      render();
    }
  }
}

function connect() {
  const source = new EventSource('/api/events');

  source.addEventListener('state', (event) => {
    dot.className = 'dot live';
    statusText.textContent = 'Live';
    try {
      applyState(JSON.parse(event.data));
    } catch (error) {
      console.error('cannot handle the state', error);
    }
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

// Show the current state right away, the event stream keeps it up to date.
fetch('/api/state')
  .then((response) => response.json())
  .then(applyState)
  .catch(() => {});

connect();
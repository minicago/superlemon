'use strict';

const form = document.getElementById('submit-form');
const notice = document.getElementById('notice');
const problemSelect = document.getElementById('problem');
const problemHint = document.getElementById('problem-hint');
const codeArea = document.getElementById('code');
const submitButton = document.getElementById('submit-button');

let problems = [];

function showNotice(kind, title, details) {
  notice.innerHTML = '';
  if (!title && !details) {
    return;
  }
  const box = document.createElement('div');
  box.className = `notice ${kind}`;
  box.innerHTML = `<strong>${title}</strong>`;
  if (details) {
    const pre = document.createElement('pre');
    pre.textContent = details;
    box.appendChild(pre);
  }
  notice.appendChild(box);
}

function describe(problem) {
  if (!problem) {
    return '';
  }
  return `${problem.timeLimit} ms · ${problem.memoryLimit} MB · ${problem.testCases} test case(s) · ${problem.comparisonMode}`;
}

function updateHint() {
  const problem = problems.find((item) => item.id === problemSelect.value);
  problemHint.textContent = describe(problem);
}

function loadProblems() {
  fetch('/api/problems')
    .then((response) => response.json())
    .then((data) => {
      problems = data.problems || [];
      problemSelect.innerHTML = problems
        .map((problem) => `<option value="${problem.id}">${problem.id} — ${problem.title}</option>`)
        .join('');

      const requested = new URLSearchParams(location.search).get('problem');
      if (requested && problems.some((problem) => problem.id === requested)) {
        problemSelect.value = requested;
      }
      updateHint();
    })
    .catch(() => {
      problemSelect.innerHTML = '<option value="">Cannot load the problems</option>';
    });
}

// The tab key indents instead of leaving the field, which is what a code
// editor is expected to do.
codeArea.addEventListener('keydown', (event) => {
  if (event.key !== 'Tab') {
    return;
  }
  event.preventDefault();

  const start = codeArea.selectionStart;
  const end = codeArea.selectionEnd;
  const value = codeArea.value;

  codeArea.value = `${value.slice(0, start)}    ${value.slice(end)}`;
  codeArea.selectionStart = start + 4;
  codeArea.selectionEnd = start + 4;
});

problemSelect.addEventListener('change', updateHint);

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  showNotice('ok', '');

  const payload = {
    name: document.getElementById('name').value.trim(),
    problem: problemSelect.value,
    code: codeArea.value,
  };

  submitButton.disabled = true;
  submitButton.textContent = 'Submitting…';

  try {
    const response = await fetch('/submit', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const answer = await response.json();

    if (!response.ok || !answer.ok) {
      showNotice('err', answer.error || 'The submission was rejected.');
      submitButton.disabled = false;
      submitButton.textContent = 'Submit for judging';
      return;
    }

    showNotice('ok', `Submission ${answer.submission.id} was queued for judging.`);
    location.href = `/result?submitted=${answer.submission.id}`;
  } catch (error) {
    showNotice('err', `The submission failed: ${error.message}`);
    submitButton.disabled = false;
    submitButton.textContent = 'Submit for judging';
  }
});

loadProblems();
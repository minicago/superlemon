'use strict';

const fs = require('fs');
const path = require('path');

// Store keeps the submissions and their results. The state is written to the
// state directory of the contest so that a restart of the server does not
// lose anything.
class Store {
  constructor(stateDir) {
    this.stateDir = stateDir;
    this.sourcesDir = path.join(stateDir, 'sources');
    this.file = path.join(stateDir, 'state.json');
    fs.mkdirSync(this.sourcesDir, { recursive: true });
    this.state = { submissions: [], counter: 0 };
    this.load();
  }

  load() {
    try {
      const raw = fs.readFileSync(this.file, 'utf8');
      const parsed = JSON.parse(raw);
      if (parsed && Array.isArray(parsed.submissions)) {
        this.state = parsed;
        this.state.counter = this.state.counter || parsed.submissions.length;
      }
    } catch (error) {
      if (error.code !== 'ENOENT') {
        console.error('[store] cannot read the state file:', error.message);
      }
    }

    // A submission that was being judged when the server stopped has to be
    // put back into the queue.
    for (const submission of this.state.submissions) {
      if (submission.status === 'judging') {
        submission.status = 'queued';
      }
    }
  }

  save() {
    const temporary = `${this.file}.tmp`;
    fs.writeFileSync(temporary, JSON.stringify(this.state, null, 2));
    fs.renameSync(temporary, this.file);
  }

  nextId() {
    this.state.counter += 1;
    return `S${String(this.state.counter).padStart(4, '0')}`;
  }

  // addSubmission stores a new submission together with a snapshot of the
  // submitted code.
  addSubmission(submission, code) {
    const id = this.nextId();
    const record = {
      id,
      name: submission.name,
      problem: submission.problem,
      problemTitle: submission.problemTitle || submission.problem,
      sourceFile: submission.sourceFile,
      submittedAt: new Date().toISOString(),
      status: 'queued',
      result: null,
      error: '',
    };

    fs.writeFileSync(path.join(this.sourcesDir, `${id}.source`), code);
    this.state.submissions.push(record);
    this.save();
    return record;
  }

  // sourceCode returns the snapshot of the code of a submission.
  sourceCode(id) {
    try {
      return fs.readFileSync(path.join(this.sourcesDir, `${id}.source`), 'utf8');
    } catch (error) {
      return '';
    }
  }

  find(id) {
    return this.state.submissions.find((submission) => submission.id === id) || null;
  }

  // update changes a submission and writes the state to disk.
  update(id, patch) {
    const submission = this.find(id);
    if (!submission) {
      return null;
    }
    Object.assign(submission, patch);
    this.save();
    return submission;
  }

  list() {
    return this.state.submissions;
  }

  // pending returns the submissions that still have to be judged.
  pending() {
    return this.state.submissions.filter((submission) => submission.status === 'queued');
  }
}

module.exports = { Store };
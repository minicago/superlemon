'use strict';

const fs = require('fs');
const path = require('path');
const { EventEmitter } = require('events');

const { judgeSubmission } = require('./judge');

// JudgeQueue judges the submissions one after another, the way Lemon does.
// It emits "update" whenever the state changed so that the web interface can
// push the new state to the browsers.
class JudgeQueue extends EventEmitter {
  constructor({ store, contest }) {
    super();
    this.store = store;
    this.contest = contest;
    this.running = false;
    this.current = null;
  }

  start() {
    this.pump();
  }

  // enqueue puts a submission at the end of the queue.
  enqueue(submission) {
    this.emit('update');
    this.pump();
  }

  get status() {
    return {
      running: this.running,
      current: this.current,
      pending: this.store.pending().length,
    };
  }

  pump() {
    if (this.running) {
      return;
    }
    const next = this.store.pending()[0];
    if (!next) {
      return;
    }

    this.running = true;
    this.current = next.id;
    this.store.update(next.id, { status: 'judging', startedAt: new Date().toISOString() });
    this.emit('update');

    this.run(next).finally(() => {
      this.running = false;
      this.current = null;
      this.emit('update');
      this.pump();
    });
  }

  async run(submission) {
    try {
      // The judge reads the program from the source directory, so the code of
      // this submission is placed there right before it is judged. This keeps
      // the directory in sync with the submissions and makes sure that the
      // judged program is exactly the one that was submitted.
      this.restoreSource(submission);

      const verdict = await judgeSubmission({
        contestant: submission.name,
        problem: submission.problem,
      });

      if (verdict.ok) {
        this.store.update(submission.id, {
          status: 'finished',
          result: verdict.result,
          finishedAt: new Date().toISOString(),
        });
      } else {
        this.store.update(submission.id, {
          status: 'failed',
          error: verdict.error,
          finishedAt: new Date().toISOString(),
        });
      }
    } catch (error) {
      this.store.update(submission.id, {
        status: 'failed',
        error: error.message,
        finishedAt: new Date().toISOString(),
      });
    }
  }

  // restoreSource writes the snapshot of the submission into the source
  // directory of the contest.
  restoreSource(submission) {
    const code = this.store.sourceCode(submission.id);
    const directory = path.join(this.contest.dir, 'source', submission.name);
    fs.mkdirSync(directory, { recursive: true });
    fs.writeFileSync(path.join(directory, submission.sourceFile), code);
  }
}

module.exports = { JudgeQueue };
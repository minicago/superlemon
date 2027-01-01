'use strict';

// The command "superlemon" starts the server with the contest of the
// current directory.
//
// The directory is searched for a Lemon contest file. A contest is created
// from the template of the release when the directory holds none, so that
// the command works in a new directory as well.

const fs = require('fs');
const path = require('path');

const { findContestFile } = require('./lib/contestfile');

const root = path.resolve(__dirname, '..');

// usage prints what the command can do.
function usage() {
  console.log(`superlemon - starts a contest with the lemon-server

Usage:
  superlemon                    start the contest of the current directory
  superlemon --dir DIRECTORY    start the contest of another directory
  superlemon --port PORT        use another port (the default is 8080)
  superlemon --host HOST        use another address (the default is 0.0.0.0)
  superlemon --password PASSWORD  protect the board and the results with a password
  superlemon --no-sample        do not create a contest when there is none
  superlemon --version          print the version
  superlemon --help             print this text

The command reads the Lemon contest file (*.cdf) of the directory and
writes the results of the judgements back into it.

With --password the contest runs in the contest mode: the board and the
results of the judgements are only shown after the password was typed. The
submission stays open, so that the contestants can send their code.`);
}

// version returns the version of the release.
function version() {
  try {
    return fs.readFileSync(path.join(root, 'VERSION'), 'utf8').trim();
  } catch (error) {
    return 'unknown';
  }
}

// parse reads the arguments of the command.
function parse(args) {
  const options = {
    directory: '',
    port: '',
    host: '',
    password: null,
    sample: true,
    help: false,
    version: false,
  };

  for (let index = 0; index < args.length; index++) {
    const argument = args[index];

    switch (argument) {
      case '--help':
      case '-h':
      case '-?':
        options.help = true;
        break;
      case '--version':
      case '-v':
        options.version = true;
        break;
      case '--no-sample':
        options.sample = false;
        break;
      case '--dir':
      case '--port':
      case '--host':
      case '--password': {
        if (index + 1 >= args.length) {
          throw new Error(`${argument} needs a value`);
        }
        index++;
        if (argument === '--dir') {
          options.directory = args[index];
        } else if (argument === '--port') {
          options.port = args[index];
        } else if (argument === '--password') {
          options.password = args[index];
        } else {
          options.host = args[index];
        }
        break;
      }
      default:
        if (argument.startsWith('--dir=')) {
          options.directory = argument.slice('--dir='.length);
        } else if (argument.startsWith('--port=')) {
          options.port = argument.slice('--port='.length);
        } else if (argument.startsWith('--password=')) {
          options.password = argument.slice('--password='.length);
        } else if (argument.startsWith('--host=')) {
          options.host = argument.slice('--host='.length);
        } else {
          throw new Error(`unknown option "${argument}"`);
        }
    }
  }

  return options;
}

// copyTree copies a directory with all the files in it.
//
// The files that are already there are not overwritten, so that the data
// of a contest is never lost.
function copyTree(source, target) {
  fs.mkdirSync(target, { recursive: true });

  for (const entry of fs.readdirSync(source, { withFileTypes: true })) {
    const from = path.join(source, entry.name);
    const to = path.join(target, entry.name);

    if (entry.isDirectory()) {
      copyTree(from, to);
      continue;
    }

    if (!fs.existsSync(to)) {
      fs.copyFileSync(from, to);
    }
  }
}

// createContest makes a new contest in a directory.
//
// The template of the release holds the contest file, the settings and the
// test data of a small contest with two tasks.
function createContest(directory) {
  const template = path.join(root, 'samples', 'contest');
  if (!fs.existsSync(template)) {
    throw new Error(`the release does not hold a template of a contest (${template})`);
  }

  copyTree(template, directory);

  const contest = findContestFile(directory);
  if (!contest) {
    throw new Error(`the template does not hold a contest file (${template})`);
  }

  return contest;
}

function main() {
  let options;
  try {
    options = parse(process.argv.slice(2));
  } catch (error) {
    console.error(`superlemon: ${error.message}`);
    console.error('run "superlemon --help" for the list of the options');
    process.exit(2);
  }

  if (options.help) {
    usage();
    return;
  }

  if (options.version) {
    console.log(`superlemon ${version()}`);
    return;
  }

  const directory = path.resolve(options.directory || process.cwd());

  let contest = findContestFile(directory);
  if (!contest) {
    if (!options.sample) {
      console.error(`superlemon: there is no Lemon contest file (*.cdf) in "${directory}"`);
      process.exit(1);
    }
    console.log(`no contest in ${directory}, a new one is created`);
    contest = createContest(directory);
  }

  if (options.port) {
    process.env.LEMON_SERVER_PORT = options.port;
  }
  if (options.host) {
    process.env.LEMON_SERVER_HOST = options.host;
  }
  if (options.password !== null) {
    if (!options.password) {
      console.error('superlemon: the password cannot be empty');
      process.exit(2);
    }

    // The password turns the contest mode on: the board and the results of
    // the judgements are only shown after the password was typed, the
    // submission stays open.
    process.env.LEMON_SERVER_CONTEST_MODE = '1';
    process.env.LEMON_SERVER_PASSWORD = options.password;
  }

  // The server reads the contest file from the arguments, so the arguments
  // of the command are replaced by the contest file.
  process.argv = [process.argv[0], process.argv[1], contest];

  require('./server');
}

main();

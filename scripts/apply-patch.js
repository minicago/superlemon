#!/usr/bin/env node
// Helper: apply a patch file with the Codex apply_patch engine.
//
// PowerShell 5.1 mangles double quotes when it forwards arguments to native
// commands, so the patch is read here and handed to codex.exe through Node's
// spawn(), which quotes argv correctly.
//
// Usage: node scripts/apply-patch.js <patch-file>
'use strict';

const fs = require('fs');
const path = require('path');
const { spawnSync } = require('child_process');

const patchFile = process.argv[2];
if (!patchFile) {
  console.error('usage: node scripts/apply-patch.js <patch-file>');
  process.exit(2);
}

const patch = fs.readFileSync(patchFile, 'utf8').replace(/^\uFEFF/, '').replace(/\r\n/g, '\n');

function findCodex() {
  if (process.env.CODEX_EXE && fs.existsSync(process.env.CODEX_EXE)) {
    return process.env.CODEX_EXE;
  }
  const home = process.env.USERPROFILE || process.env.HOME || '';
  const releases = path.join(home, '.codex', 'packages', 'app-server-daemon', 'releases');
  if (!fs.existsSync(releases)) return null;
  for (const entry of fs.readdirSync(releases)) {
    const candidate = path.join(releases, entry, 'bin', 'codex.exe');
    if (fs.existsSync(candidate)) return candidate;
  }
  return null;
}

const codex = findCodex();
if (!codex) {
  console.error('cannot locate codex.exe');
  process.exit(2);
}

const result = spawnSync(codex, ['--codex-run-as-apply-patch', patch], {
  stdio: 'inherit',
  windowsHide: true,
});
process.exit(result.status === null ? 1 : result.status);
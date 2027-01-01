'use strict';

// The contest mode hides the leaderboard and the results of the judgements
// behind a password.
//
// The password is never part of a URL. A browser that typed the password
// gets a signed cookie, so that the server does not have to keep a session
// and every browser can be locked again on its own.

const crypto = require('crypto');

// The name of the cookie that holds the signature of the password.
const COOKIE_NAME = 'superlemon_access';

// hashPassword returns the hash of a password. Two passwords are compared
// through their hashes, so that the length of the password is not leaked.
function hashPassword(password) {
  return crypto.createHash('sha256').update(String(password), 'utf8').digest();
}

// createAccess builds the access control of the contest mode.
//
// Without a password the contest mode stays off, so that the server behaves
// exactly like it did before.
function createAccess(options = {}) {
  const password = options.password === undefined || options.password === null
    ? ''
    : String(options.password);
  const enabled = Boolean(options.enabled) && password !== '';
  const hours = Number(options.hours) > 0 ? Number(options.hours) : 12;
  const ttl = Math.round(hours * 3600 * 1000);

  // The key of the signatures. It is made from the password, so that a
  // password that is changed invalidates the cookies of the old password.
  const key = crypto.createHash('sha256').update(`lemon-server:${password}`, 'utf8').digest();

  // sign makes the signature of an expiry.
  function sign(expires) {
    return crypto.createHmac('sha256', key).update(String(expires), 'utf8').digest('hex');
  }

  // token creates the value of the cookie of an unlocked browser.
  function token() {
    const expires = Date.now() + ttl;
    return `${expires}.${sign(expires)}`;
  }

  // valid checks the value of the cookie of a browser.
  function valid(value) {
    if (typeof value !== 'string' || value === '') {
      return false;
    }

    const index = value.indexOf('.');
    if (index <= 0) {
      return false;
    }

    const expires = Number(value.slice(0, index));
    const signature = value.slice(index + 1);
    if (!Number.isFinite(expires) || expires <= Date.now()) {
      return false;
    }

    const expected = sign(expires);
    if (signature.length !== expected.length) {
      return false;
    }

    return crypto.timingSafeEqual(
      Buffer.from(signature, 'utf8'),
      Buffer.from(expected, 'utf8'),
    );
  }

  // cookies returns the cookies of a request.
  function cookies(request) {
    const header = (request.headers && request.headers.cookie) || '';
    const result = {};

    for (const part of header.split(';')) {
      const index = part.indexOf('=');
      if (index <= 0) {
        continue;
      }
      const name = part.slice(0, index).trim();
      let value = part.slice(index + 1).trim();
      try {
        value = decodeURIComponent(value);
      } catch (error) {
        // A cookie that cannot be decoded is simply ignored.
      }
      result[name] = value;
    }

    return result;
  }

  return {
    // enabled tells whether the results of the contest are protected.
    enabled,

    // password is the password of the contest.
    password,

    // hours is the time a browser stays unlocked.
    hours,

    // unlocked tells whether a request may see the results of the contest.
    unlocked(request) {
      if (!enabled) {
        return true;
      }
      return valid(cookies(request)[COOKIE_NAME]);
    },

    // check compares a password with the password of the contest.
    check(value) {
      if (!enabled) {
        return true;
      }
      return crypto.timingSafeEqual(hashPassword(value), hashPassword(password));
    },

    // cookie builds the cookie that unlocks a browser.
    cookie() {
      return `${COOKIE_NAME}=${encodeURIComponent(token())}; Path=/; HttpOnly; SameSite=Lax; Max-Age=${Math.round(ttl / 1000)}`;
    },

    // clearCookie builds the cookie that locks a browser again.
    clearCookie() {
      return `${COOKIE_NAME}=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0`;
    },
  };
}

module.exports = { createAccess, COOKIE_NAME };

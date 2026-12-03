import { spawn } from 'node:child_process';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

export async function waitFor(check, label, attempts = 200, intervalMs = 100) {
  for (let attempt = 0; attempt < attempts; attempt++) {
    const result = await check();
    if (result) return result;
    await delay(intervalMs);
  }
  throw Error('Timed out: ' + label);
}

export function browserCommands(
  socket,
  onMessage,
  commandTimeoutMs,
  commandError = (_method, error) => error,
) {
  let sequence = 0;
  const pending = new Map();
  socket.addEventListener('message', (event) => {
    const message = JSON.parse(event.data);
    onMessage(message);
    const request = pending.get(message.id);
    if (!request) return;
    pending.delete(message.id);
    if (message.error)
      request.reject(commandError(request.method, message.error));
    else request.resolve(message.result);
  });

  return function call(method, params = {}) {
    return new Promise((resolve, reject) => {
      const id = ++sequence;
      pending.set(id, { resolve, reject, method });
      socket.send(JSON.stringify({ id, method, params }));
      setTimeout(() => {
        if (pending.delete(id)) reject(Error(method + ' timed out'));
      }, commandTimeoutMs).unref();
    });
  };
}

export async function openBrowserSession(
  profilePrefix,
  onMessage,
  { startupAttempts, startupIntervalMs, commandTimeoutMs = 30_000 } = {},
) {
  const profile = await mkdtemp(path.join(tmpdir(), profilePrefix));
  let browser;
  let browserClosed;
  let browserError;
  let socket;

  async function close() {
    try {
      socket?.close();
      if (
        browser?.pid &&
        browser.exitCode === null &&
        browser.signalCode === null
      )
        browser.kill('SIGTERM');
      await browserClosed;
    } finally {
      await rm(profile, { recursive: true, force: true });
    }
  }

  try {
    browser = spawn(
      process.env.CHROME_BIN ||
        '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
      [
        '--headless=new',
        '--remote-debugging-port=0',
        `--user-data-dir=${profile}`,
        '--no-first-run',
        '--disable-background-networking',
        '--proxy-server=http://127.0.0.1:1',
        '--no-default-browser-check',
        'about:blank',
      ],
      { stdio: 'ignore' },
    );
    browserClosed = new Promise((resolve) => browser.once('close', resolve));
    browser.on('error', (error) => {
      browserError = error;
    });
    const port = await waitFor(
      async () => {
        if (browserError) throw browserError;
        if (browser.exitCode !== null || browser.signalCode !== null)
          throw Error('Chrome exited before opening its debugging port');
        return readFile(path.join(profile, 'DevToolsActivePort'), 'utf8').then(
          (info) => info.split('\n')[0],
          () => '',
        );
      },
      'Chrome',
      startupAttempts,
      startupIntervalMs,
    );
    const targets = await (
      await fetch(`http://127.0.0.1:${port}/json/list`)
    ).json();
    const target = targets.find((entry) => entry.type === 'page');
    if (!target?.webSocketDebuggerUrl)
      throw Error('Chrome did not expose a page debugging target');

    socket = new WebSocket(target.webSocketDebuggerUrl);
    await new Promise((resolve, reject) => {
      socket.addEventListener('open', resolve, { once: true });
      const failed = () => reject(Error('Chrome debugging connection failed'));
      socket.addEventListener('error', failed, { once: true });
      socket.addEventListener('close', failed, { once: true });
    });

    const call = browserCommands(socket, onMessage, commandTimeoutMs);

    async function evaluate(expression) {
      const result = await call('Runtime.evaluate', {
        expression,
        awaitPromise: true,
        returnByValue: true,
      });
      if (result.exceptionDetails)
        throw Error(JSON.stringify(result.exceptionDetails));
      return result.result.value;
    }

    return { call, evaluate, profile, close };
  } catch (error) {
    await close();
    throw error;
  }
}

export function browserCookiesFromHeader(cookie) {
  return cookie.split('; ').map((pair) => {
    const separator = pair.indexOf('=');
    return { name: pair.slice(0, separator), value: pair.slice(separator + 1) };
  });
}

export function setBrowserCookies(call, base, cookies) {
  return call('Network.setCookies', {
    cookies: cookies.map(({ name, value }) => ({ name, value, url: base })),
  });
}

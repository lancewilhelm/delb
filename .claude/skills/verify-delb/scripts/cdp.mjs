// Chrome DevTools driver for verify-delb journeys. Import it from a journey
// script that drive.sh runs; drive.sh sets DELB_VERIFY_URL, DELB_VERIFY_DIR,
// and DELB_VERIFY_EVIDENCE for the named run.
//
//   import { open } from '../cdp.mjs';
//   const ui = await open('my-journey');            // headless Chrome, temp profile
//   await ui.navigate('/register');
//   await ui.fill(ui.q('input[placeholder="email"]'), 'a@example.invalid');
//   await ui.click(ui.byText('button', 'Register'));
//   await ui.until(`location.pathname === '/'`, 'dashboard after register');
//   await ui.proof('registered');                   // screenshot + accessibility snapshot
//   ui.pass('registration lands on the dashboard');
//   await ui.close();                               // writes results.json, console.log
//
// Element arguments are JavaScript expressions that evaluate to one element
// in the page. Build them with q(), byText(), or byLabel().
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync, rmSync } from 'node:fs';
import { mkdir, mkdtemp, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { browserCommands } from '../../../../review/browser-session.mjs';

export const base = (process.env.DELB_VERIFY_URL || '').replace(/\/$/, '');
export const worktree = process.env.DELB_VERIFY_DIR || '';
const evidenceRoot = process.env.DELB_VERIFY_EVIDENCE || '';

function preflight() {
  assert.match(
    base,
    /^http:\/\/127\.0\.0\.1:\d+$/,
    'DELB_VERIFY_URL must be a loopback demo URL; run journeys through drive.sh',
  );
  assert.ok(worktree && evidenceRoot, 'run journeys through drive.sh');
}

export async function open(
  journey,
  { width = 1280, height = 900, mobile = false, app = false, camera = '' } = {},
) {
  preflight();
  assert.equal(
    (
      await readFile(
        path.join(worktree, 'review/demo/.synthetic-review'),
        'utf8',
      )
    ).trim(),
    'synthetic-delb-review',
    'refusing to drive a server that is not the synthetic demo',
  );
  const evidence = path.join(evidenceRoot, journey);
  await mkdir(evidence, { recursive: true });
  const chrome =
    process.env.CHROME_BIN ||
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
  assert.ok(
    existsSync(chrome),
    `Chrome not found at ${chrome}; set CHROME_BIN`,
  );
  const profile = await mkdtemp(path.join(tmpdir(), 'delb-verify-chrome-'));
  const browser = spawn(
    chrome,
    [
      '--headless=new',
      '--remote-debugging-port=0',
      `--user-data-dir=${profile}`,
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-background-networking',
      // Blocks every non-loopback request from the page.
      '--proxy-server=http://127.0.0.1:1',
      // A Y4M file that plays in a loop as the camera, without a permission prompt.
      ...(camera
        ? [
            '--use-fake-ui-for-media-stream',
            '--use-fake-device-for-media-stream',
            `--use-file-for-fake-video-capture=${camera}`,
          ]
        : []),
      // An app window reports `display-mode: standalone`, as an installed app does.
      app ? `--app=${base}/` : 'about:blank',
    ],
    { stdio: 'ignore' },
  );

  let port;
  for (let i = 0; i < 100 && !port; i++) {
    port = await readFile(
      path.join(profile, 'DevToolsActivePort'),
      'utf8',
    ).then(
      (t) => t.split('\n')[0],
      () => '',
    );
    if (!port) await delay(100);
  }
  assert.ok(port, 'Chrome did not open its debugging port');
  const targets = await (
    await fetch(`http://127.0.0.1:${port}/json/list`)
  ).json();
  const ws = new WebSocket(
    targets.find((t) => t.type === 'page').webSocketDebuggerUrl,
  );
  await new Promise((r) => ws.addEventListener('open', r, { once: true }));

  const consoleLines = [];
  const results = [];
  const listeners = [];
  const call = browserCommands(
    ws,
    (m) => {
      if (m.method === 'Runtime.exceptionThrown')
        consoleLines.push(
          `EXCEPTION ${m.params.exceptionDetails.exception?.description ?? m.params.exceptionDetails.text}`,
        );
      if (
        m.method === 'Runtime.consoleAPICalled' &&
        ['error', 'warning'].includes(m.params.type)
      )
        consoleLines.push(
          `${m.params.type.toUpperCase()} ${m.params.args.map((a) => a.value ?? a.description ?? '').join(' ')}`,
        );
      if (
        m.method === 'Network.responseReceived' &&
        m.params.response.status >= 400
      )
        consoleLines.push(
          `HTTP ${m.params.response.status} ${m.params.response.url}`,
        );
      for (const l of listeners) l(m);
    },
    20_000,
    (method, error) => Error(method + ': ' + error.message),
  );

  async function evaluate(expression) {
    const r = await call('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
    });
    if (r.exceptionDetails)
      throw Error(
        r.exceptionDetails.exception?.description ??
          JSON.stringify(r.exceptionDetails),
      );
    return r.result.value;
  }
  async function until(expression, label = expression, timeoutMs = 10000) {
    const end = Date.now() + timeoutMs;
    for (;;) {
      try {
        const v = await evaluate(expression);
        if (v) return v;
      } catch {
        // The page may be mid-navigation; retry until the deadline.
      }
      if (Date.now() > end) {
        await screenshot(`timeout-${results.length}`).catch(() => {});
        throw Error(`Timed out waiting for: ${label}`);
      }
      await delay(100);
    }
  }
  async function center(el) {
    await until(el, `element ${el}`);
    return evaluate(
      `(()=>{const el=${el};el.scrollIntoView({block:'center'});const r=el.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}})()`,
    );
  }
  async function click(el, button = 'left') {
    const at = await center(el);
    await call('Input.dispatchMouseEvent', { type: 'mouseMoved', ...at });
    await call('Input.dispatchMouseEvent', {
      type: 'mousePressed',
      button,
      buttons: button === 'right' ? 2 : 1,
      clickCount: 1,
      ...at,
    });
    await call('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      button,
      clickCount: 1,
      ...at,
    });
  }
  async function press(key, code = key, keyCode) {
    const k = {
      key,
      code,
      ...(keyCode ? { windowsVirtualKeyCode: keyCode } : {}),
    };
    await call('Input.dispatchKeyEvent', { type: 'keyDown', ...k });
    await call('Input.dispatchKeyEvent', { type: 'keyUp', ...k });
  }
  async function fill(el, text) {
    await click(el);
    await evaluate(`(${el}).select?.()`);
    await call('Input.insertText', { text });
  }
  async function navigate(route) {
    await call('Page.navigate', { url: base + route });
    await until('document.readyState === "complete"', `load ${route}`);
  }
  async function setFiles(el, files) {
    const { result } = await call('Runtime.evaluate', { expression: el });
    assert.ok(result.objectId, `no element for ${el}`);
    await call('DOM.setFileInputFiles', {
      objectId: result.objectId,
      files: files.map((f) => path.resolve(f)),
    });
  }
  async function screenshot(name) {
    const file = path.join(evidence, `${name}.png`);
    const { data } = await call('Page.captureScreenshot', { format: 'png' });
    await writeFile(file, Buffer.from(data, 'base64'));
    return file;
  }
  async function axSnapshot(name) {
    const { nodes } = await call('Accessibility.getFullAXTree');
    const lines = nodes
      .filter(
        (n) =>
          !n.ignored &&
          n.name?.value &&
          !['StaticText', 'InlineTextBox', 'generic', 'none'].includes(
            n.role?.value,
          ),
      )
      .map((n) => `${n.role.value} "${n.name.value}"`);
    const file = path.join(evidence, `${name}.aria.txt`);
    await writeFile(
      file,
      `url: ${await evaluate('location.href')}\n${lines.join('\n')}\n`,
    );
    return file;
  }
  async function proof(name) {
    return { png: await screenshot(name), aria: await axSnapshot(name) };
  }
  // Calls the API with the browser's own session cookies, for side-effect checks.
  async function api(route, { method = 'GET', body } = {}) {
    const { cookies } = await call('Network.getCookies', { urls: [base] });
    const res = await fetch(base + route, {
      method,
      headers: {
        Origin: base,
        Cookie: cookies.map((c) => `${c.name}=${c.value}`).join('; '),
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
    const text = await res.text();
    let json;
    try {
      json = JSON.parse(text);
    } catch {
      json = undefined;
    }
    return { status: res.status, json, text };
  }
  function pass(label, detail) {
    results.push({ label, ...(detail === undefined ? {} : { detail }) });
    console.log('PASS', label);
  }
  async function close({ failed } = {}) {
    await writeFile(
      path.join(evidence, 'results.json'),
      JSON.stringify(
        {
          journey,
          base,
          failed: failed ? String(failed) : null,
          passed: results,
        },
        null,
        2,
      ) + '\n',
    );
    await writeFile(
      path.join(evidence, 'console.log'),
      consoleLines.join('\n') + '\n',
    );
    ws.close();
    if (browser.exitCode === null) {
      const closed = new Promise((r) => browser.once('close', r));
      browser.kill();
      await closed;
    }
    // Chrome's helper processes can still write to the profile here. The
    // promise version of rm sometimes never settles when they do.
    rmSync(profile, { recursive: true, force: true, maxRetries: 5 });
    console.log(`evidence: ${evidence}`);
  }

  await call('Page.enable');
  await call('Runtime.enable');
  await call('Network.enable');
  await call('Accessibility.enable');
  await call('Emulation.setDeviceMetricsOverride', {
    width,
    height,
    deviceScaleFactor: 1,
    mobile,
  });

  return {
    call,
    evaluate,
    until,
    click,
    press,
    fill,
    navigate,
    setFiles,
    screenshot,
    axSnapshot,
    proof,
    api,
    pass,
    close,
    evidence,
    consoleLines,
    onEvent: (fn) => listeners.push(fn),
    // Element-expression builders.
    q: (selector) => `document.querySelector(${JSON.stringify(selector)})`,
    byText: (selector, text) =>
      `[...document.querySelectorAll(${JSON.stringify(selector)})].find(el=>el.offsetParent!==null&&el.textContent.trim()===${JSON.stringify(text)})`,
    byLabel: (label) =>
      `document.querySelector(${JSON.stringify(`[aria-label="${label}"]`)})`,
  };
}

// Runs a journey body and always closes the browser, recording a failure.
export async function journey(name, options, body) {
  const ui = await open(name, options);
  try {
    await body(ui);
    await ui.close();
  } catch (error) {
    await ui.screenshot('failure').catch(() => {});
    await ui.close({ failed: error.stack || error });
    console.error('FAIL', error.message);
    process.exitCode = 1;
  }
}

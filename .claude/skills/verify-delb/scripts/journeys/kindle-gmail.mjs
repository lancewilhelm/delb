// Journey: the owner connects the server's Gmail account for Send to Kindle in
// Settings → Admin → Kindle and adds a Reader. The Reader saves a Kindle
// address, sees the sender address to approve, and sends a book from the full
// app and from the Kindle view. The Reader gets 403 from every admin Gmail
// endpoint. The owner disconnects, and the Reader is told to ask an admin. A
// grant with an extra scope is refused. Google is the only fake: a loopback
// server in this script plays the consent screen and the token, revoke, and
// Gmail send endpoints. Delb reaches it through DELB_TEST_GOOGLE_URL.
//
//   DELB_TEST_GOOGLE_URL=http://127.0.0.1:4399 scripts/launch.sh <run-name>
//   scripts/drive.sh <run-name> kindle-gmail.mjs
//
// To include SMTP, generate a self-signed certificate with IP SAN 127.0.0.1
// (cert.pem and key.pem). Set SSL_CERT_FILE to cert.pem when launching and
// DELB_VERIFY_SMTP_CERT_DIR to its directory when driving. Use Go 1.27+ on macOS
// so the disposable process can trust the fixture without changing the keychain.
//
// Needs a fresh run, because the first account must become the owner. Set
// DELB_VERIFY_GOOGLE_PORT when 4399 is taken, and launch with that port.
import assert from 'node:assert/strict';
import { createHash, randomBytes } from 'node:crypto';
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import {
  browserCookiesFromHeader,
  setBrowserCookies,
} from '../../../../../review/browser-session.mjs';
import { sessionCookieHeader } from '../../../../../review/fetch-auth.mjs';
import { base, journey, worktree } from '../cdp.mjs';
import { startSMTPRelay } from './kindle-smtp-relay.mjs';

const sendScope = 'https://www.googleapis.com/auth/gmail.send';
const clientId = '12345-synthetic.apps.googleusercontent.com';
const clientSecret = `GOCSPX-synthetic-${randomBytes(6).toString('hex')}`;
const refreshToken = `synthetic-refresh-${randomBytes(6).toString('hex')}`;
const gmailAddress = 'delb-books@example.invalid';
const adminPath = '/api/settings/admin/kindle-gmail';
const kindleAddress = 'reader@kindle.com';
const smtpPath = '/api/settings/admin/kindle-smtp';
const smtpAddress = 'smtp-books@example.invalid';
const smtpPassword = `synthetic-smtp-${randomBytes(6).toString('hex')}`;
const smtpCertDir = process.env.DELB_VERIFY_SMTP_CERT_DIR;
const relay = smtpCertDir
  ? await startSMTPRelay({
      dir: smtpCertDir,
      username: smtpAddress,
      password: smtpPassword,
    })
  : null;
const kindleAgent =
  'Mozilla/5.0 (X11; U; Linux armv7l like Android; en-us) AppleWebKit/537.36 (KHTML, like Gecko) Version/5.0 Safari/537.36 Kindle Build/1.0';
const googlePort = Number(process.env.DELB_VERIFY_GOOGLE_PORT || 4399);
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');
const b64url = (bytes) => Buffer.from(bytes).toString('base64url');

// The fake Google. It records every call so the journey can check side effects.
const google = {
  scope: sendScope,
  challenge: '',
  issued: new Set(),
  consents: [],
  tokens: [],
  revoked: [],
  messages: [],
};
const fake = createServer(async (req, res) => {
  const url = new URL(req.url, `http://127.0.0.1:${googlePort}`);
  const chunks = [];
  for await (const chunk of req) chunks.push(chunk);
  const body = Buffer.concat(chunks);
  const form = new URLSearchParams(body.toString());
  const json = (status, value) => {
    res.writeHead(status, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify(value));
  };
  if (req.method === 'GET' && url.pathname === '/o/oauth2/v2/auth') {
    const query = Object.fromEntries(url.searchParams);
    google.consents.push(query);
    google.challenge = query.code_challenge;
    const back = new URL(query.redirect_uri);
    back.search = new URLSearchParams({
      code: 'synthetic-code',
      state: query.state,
      scope: query.scope,
    });
    res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
    const esc = (s) =>
      String(s).replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
    res.end(`<!doctype html><title>Fake Google consent</title>
<main style="font:16px system-ui;max-width:40rem;margin:3rem auto">
<h1>Fake Google consent</h1><p>Synthetic stand-in for accounts.google.com.</p>
<dl><dt>Client</dt><dd>${esc(query.client_id)}</dd><dt>Requested scope</dt><dd id="scope">${esc(query.scope)}</dd>
<dt>Account</dt><dd>${esc(query.login_hint)}</dd></dl>
<a id="allow" href="${esc(back)}" style="padding:.5rem 1rem;border:1px solid">Allow</a></main>`);
    return;
  }
  if (req.method === 'POST' && url.pathname === '/token') {
    google.tokens.push(Object.fromEntries(form));
    const grant = form.get('grant_type');
    const verifier = b64url(
      createHash('sha256')
        .update(form.get('code_verifier') ?? '')
        .digest(),
    );
    const ok =
      form.get('client_id') === clientId &&
      form.get('client_secret') === clientSecret &&
      (grant === 'authorization_code'
        ? form.get('code') === 'synthetic-code' && verifier === google.challenge
        : grant === 'refresh_token' &&
          form.get('refresh_token') === refreshToken &&
          !google.revoked.includes(refreshToken));
    if (!ok) return json(400, { error: 'invalid_grant' });
    const access = `synthetic-access-${google.tokens.length}`;
    google.issued.add(access);
    return json(200, {
      access_token: access,
      expires_in: 3599,
      scope: google.scope,
      token_type: 'Bearer',
      ...(grant === 'authorization_code'
        ? { refresh_token: refreshToken }
        : {}),
    });
  }
  if (req.method === 'POST' && url.pathname === '/revoke') {
    google.revoked.push(form.get('token'));
    return json(200, {});
  }
  if (
    req.method === 'POST' &&
    url.pathname === '/upload/gmail/v1/users/me/messages/send'
  ) {
    const token = (req.headers.authorization ?? '').replace(/^Bearer /, '');
    if (!google.issued.has(token)) return json(401, { error: { code: 401 } });
    google.messages.push({
      uploadType: url.searchParams.get('uploadType'),
      contentType: req.headers['content-type'],
      contentLength: Number(req.headers['content-length']),
      body,
    });
    return json(200, { id: `synthetic-${google.messages.length}` });
  }
  json(404, { error: 'not found' });
});
await new Promise((resolve) => fake.listen(googlePort, '127.0.0.1', resolve));

// Decodes the single base64 attachment of a Gmail RFC 822 upload.
function parseMessage(raw) {
  const text = raw.toString('latin1');
  const [head] = text.split('\r\n\r\n');
  const header = (name) =>
    head.match(new RegExp(`^${name}: (.*)$`, 'mi'))?.[1]?.trim();
  const boundary = header('Content-Type').match(/boundary=("?)([^";]+)\1/)[2];
  const part = text.split(`--${boundary}`)[1];
  const encoded = part.slice(part.indexOf('\r\n\r\n') + 4);
  return {
    from: header('From'),
    to: header('To'),
    attachment: Buffer.from(encoded.replace(/\s+/g, ''), 'base64'),
  };
}

function senderRows() {
  const db = new DatabaseSync(path.join(worktree, 'review/demo/synthetic.db'), {
    readOnly: true,
  });
  try {
    return db.prepare('SELECT * FROM kindle_gmail_sender').all();
  } finally {
    db.close();
  }
}

const credentialValues = [
  clientSecret,
  refreshToken,
  'synthetic-access-',
  smtpPassword,
];
function assertNoCredential(text, where) {
  for (const value of credentialValues)
    assert.ok(!text.includes(value), `${where} contains ${value}`);
}

try {
  await journey('kindle-gmail', {}, async (ui) => {
    const { q, byText, call } = ui;
    const desktop = async () => {
      await call('Emulation.setUserAgentOverride', { userAgent: '' });
      await call('Emulation.setDeviceMetricsOverride', {
        width: 1280,
        height: 900,
        deviceScaleFactor: 1,
        mobile: false,
      });
    };
    const kindleDevice = async () => {
      await call('Emulation.setUserAgentOverride', { userAgent: kindleAgent });
      await call('Emulation.setDeviceMetricsOverride', {
        width: 632,
        height: 840,
        deviceScaleFactor: 1,
        mobile: true,
      });
    };
    const sessionCookies = async () =>
      (await call('Network.getCookies', { urls: [base] })).cookies;
    const useSession = async (cookies) => {
      await call('Network.clearBrowserCookies');
      await setBrowserCookies(call, base, cookies);
    };
    const scrollTo = (selector, block = 'start') =>
      ui.evaluate(
        `document.querySelector(${JSON.stringify(selector)}).scrollIntoView({block:'${block}'})`,
      );
    ui.onEvent((m) => {
      if (m.method === 'Page.javascriptDialogOpening')
        void call('Page.handleJavaScriptDialog', { accept: true });
    });

    // Setup through the API: the first account is the owner, who uploads one
    // EPUB. A Reader sees every book because no tag rules exist.
    const signup = await fetch(base + '/api/auth/sign-up/email', {
      method: 'POST',
      headers: { Origin: base, 'Content-Type': 'application/json' },
      body: JSON.stringify({
        email: 'owner@example.invalid',
        name: 'Synthetic Owner',
        password: randomBytes(16).toString('hex'),
      }),
    });
    assert.equal(signup.status, 200, await signup.clone().text());
    const ownerCookie = sessionCookieHeader(signup.headers);
    const ownerCookies = browserCookiesFromHeader(ownerCookie);
    await useSession(ownerCookies);
    const owner = (await ui.api('/api/auth/get-session')).json.user;
    assert.equal(owner.role, 'owner');
    const epub = await readFile(
      path.join(worktree, 'review/demo/ordinary.epub'),
    );
    const upload = new FormData();
    upload.append(
      'file',
      new Blob([epub], { type: 'application/epub+zip' }),
      'ordinary.epub',
    );
    const uploaded = await fetch(base + '/api/books/upload', {
      method: 'POST',
      headers: { Origin: base, Cookie: ownerCookie },
      body: upload,
    });
    assert.equal(uploaded.status, 200, await uploaded.clone().text());
    const book = (await uploaded.json()).data.results.find(
      (r) => r.success,
    ).book;

    // 1. The owner opens Settings → Admin → Kindle and connects Gmail.
    await ui.navigate('/settings/admin/kindle');
    const method = (name) => byText('button', name);
    await ui.until(method('Gmail OAuth'), 'delivery methods');
    await ui.proof('00-delivery-methods');
    await ui.click(method('Gmail OAuth'));
    await ui.until(
      `document.body.innerText.includes('Send from Gmail') && document.body.innerText.includes('Not connected')`,
      'Gmail section in Settings → Admin → Kindle',
    );
    const status = await ui.api(adminPath);
    assert.equal(status.status, 200, status.text);
    assert.equal(status.json.connected, false);
    assert.equal(status.json.redirectUri, `${base}${adminPath}/callback`);
    const page = await ui.evaluate('document.body.innerText');
    for (const text of [
      'Create a Google Cloud project',
      'enable the Gmail API',
      '7 days',
      'unverified app',
      sendScope,
      'Web application',
      `${base}${adminPath}/callback`,
      'Approved Personal Document E-mail List',
      'send any email as the account that you connect',
      'can’t read the account’s mail',
      'only to send books that readers choose to their own Kindle addresses',
      'Every reader’s deliveries come from this one address',
      'just for Delb deliveries',
      '500 emails a day',
      'encrypted on this server',
      'Disconnect Gmail here',
      'isn’t affiliated with Google or Amazon',
    ])
      assert.ok(page.includes(text), `admin page shows "${text}"`);
    await scrollTo('#kindle-gmail-heading');
    await ui.proof('01-admin-guidance-and-disclaimer');
    await scrollTo('[aria-label="Set up Gmail sending"]');
    await ui.proof('02-admin-guidance-steps');
    ui.pass('admin: Kindle tab shows the steps, redirect URI, and disclaimer', {
      redirectUri: status.json.redirectUri,
    });

    await ui.fill(q('input[placeholder="delb-books@gmail.com"]'), gmailAddress);
    await ui.fill(
      q('input[placeholder="1234-abc.apps.googleusercontent.com"]'),
      clientId,
    );
    await ui.fill(q('input[type="password"]'), clientSecret);
    await ui.proof('03-admin-credentials-entered');
    await ui.click(byText('button', 'Connect Gmail'));
    await ui.until(
      `location.host === '127.0.0.1:${googlePort}' && document.querySelector('#allow')`,
      'fake Google consent screen',
    );
    await ui.proof('04-fake-google-consent');
    const consent = google.consents.at(-1);
    assert.equal(consent.scope, sendScope);
    assert.equal(consent.code_challenge_method, 'S256');
    assert.equal(consent.redirect_uri, `${base}${adminPath}/callback`);
    assert.ok(consent.state.length >= 43);
    await ui.click(q('#allow'));
    await ui.until(
      `location.origin === ${JSON.stringify(base)} && location.pathname === '/settings/admin/kindle' && document.body.innerText.includes('Connected as') && document.body.innerText.includes('Gmail is connected.')`,
      'back in admin settings and connected',
    );
    await scrollTo('#kindle-gmail-heading');
    await ui.proof('05-admin-connected');
    const rows = senderRows();
    assert.equal(rows.length, 1);
    assertNoCredential(JSON.stringify(rows), 'kindle_gmail_sender');
    assert.equal(rows[0].id, 1);
    assert.equal(rows[0].sender_address, gmailAddress);
    assert.equal(rows[0].granted_scope, sendScope);
    assert.equal(rows[0].connected_by, owner.id);
    ui.pass('connect: status shows Connected and the row holds ciphertext', {
      scope: consent.scope,
      row: {
        ...rows[0],
        encrypted_client_secret: `${rows[0].encrypted_client_secret.slice(0, 12)}… (${rows[0].encrypted_client_secret.length} chars)`,
        encrypted_refresh_token: `${rows[0].encrypted_refresh_token.slice(0, 12)}… (${rows[0].encrypted_refresh_token.length} chars)`,
      },
    });

    // 2. The owner adds a Reader in Settings → Admin → Users.
    const readerEmail = 'reader@example.invalid';
    const readerPassword = randomBytes(12).toString('hex');
    await ui.navigate('/settings/admin/users');
    await ui.until(byText('button', 'add user'), 'add user button');
    await ui.click(byText('button', 'add user'));
    await ui.until(
      `document.body.innerText.includes('create new user')`,
      'create user dialog',
    );
    await ui.fill(q('input[placeholder="name"]'), 'Synthetic Reader');
    await ui.fill(q('input[placeholder="email"]'), readerEmail);
    await ui.fill(q('input[placeholder="password"]'), readerPassword);
    await ui.proof('06-owner-creates-reader');
    await ui.click(byText('button', 'create'));
    await ui.until(
      `document.body.innerText.includes(${JSON.stringify(readerEmail)}) && !document.body.innerText.includes('create new user')`,
      'Reader in the user list',
    );
    await ui.proof('07-reader-created');
    ui.pass('users: the owner created a Reader account');

    // 3. The Reader signs in and sees only the Kindle address and the sender.
    await call('Network.clearBrowserCookies');
    await ui.navigate('/login');
    await ui.until(q('input[placeholder="email"]'), 'login form');
    await ui.fill(q('input[placeholder="email"]'), readerEmail);
    await ui.fill(q('input[placeholder="password"]'), readerPassword);
    await ui.click(byText('button', 'Login'));
    await ui.until(`location.pathname === '/'`, 'Reader signed in');
    const readerCookies = await sessionCookies();
    assert.equal(
      (await ui.api('/api/auth/get-session')).json.user.role,
      'reader',
    );
    await ui.navigate('/settings/connections');
    await ui.until(
      `document.body.innerText.includes('Approve') && document.body.innerText.includes(${JSON.stringify(gmailAddress)})`,
      'sender address to approve',
    );
    const readerPage = await ui.evaluate('document.body.innerText');
    for (const text of [
      'Client ID',
      'Client secret',
      'Connect Gmail',
      'Send from Gmail',
    ])
      assert.ok(!readerPage.includes(text), `Reader settings show "${text}"`);
    const kindle = await ui.api('/api/kindle');
    assertNoCredential(kindle.text, 'GET /api/kindle');
    assert.deepEqual(kindle.json, {
      available: true,
      maxAttachmentBytes: 23 * 1024 * 1024,
      sender: 'gmail',
      senderAddress: gmailAddress,
    });
    await ui.fill(q('input[placeholder="name@kindle.com"]'), kindleAddress);
    await ui.click(byText('button', 'Save Kindle email'));
    await ui.until(
      `document.body.innerText.includes('Kindle email saved.')`,
      'Kindle email saved',
    );
    await ui.proof('08-reader-kindle-settings');
    ui.pass('reader: Kindle settings show the address field and the sender', {
      api: kindle.json,
    });

    // 4. The Reader sends from the full app and from the Kindle view.
    await ui.navigate(`/books/${book.id}`);
    await ui.until(byText('button', 'Send to Kindle'), 'Send to Kindle button');
    await ui.click(byText('button', 'Send to Kindle'));
    await ui.until(
      `document.querySelector('[aria-label="Send to Kindle"]')?.innerText.includes(${JSON.stringify(`Sends from ${gmailAddress}.`)})`,
      'dialog names the sender address',
    );
    await ui.proof('09-reader-full-app-send-dialog');
    await ui.click(byText('button', 'Send book'));
    await ui.until(
      `document.querySelector('[aria-label="Send to Kindle"] [role=status]')?.innerText.includes('accepted the book')`,
      'send confirmation',
      20000,
    );
    await ui.proof('10-reader-full-app-sent');
    assert.equal(google.messages.length, 1);
    const first = google.messages[0];
    const firstMessage = parseMessage(first.body);
    assert.equal(first.uploadType, 'media');
    assert.equal(first.contentType, 'message/rfc822');
    assert.equal(first.contentLength, first.body.length);
    assert.equal(firstMessage.to, kindleAddress);
    assert.equal(firstMessage.from, gmailAddress);
    assert.equal(sha(firstMessage.attachment), sha(epub));
    ui.pass('full app: the Reader’s book went out from the admin’s Gmail', {
      to: firstMessage.to,
      from: firstMessage.from,
      bytes: firstMessage.attachment.length,
      sha256: sha(firstMessage.attachment),
    });

    await kindleDevice();
    await ui.navigate(`/books/${book.id}`);
    await ui.until(
      `location.pathname === '/kindle/books/${book.id}'`,
      'Kindle redirects to the Kindle view',
    );
    await scrollTo('#send-to-kindle');
    assert.equal(
      await ui.evaluate(`document.querySelector('#kindle-email').value`),
      kindleAddress,
    );
    assert.ok(
      (
        await ui.evaluate(`document.querySelector('#send-to-kindle').innerText`)
      ).includes(`Delb sends from ${gmailAddress}`),
    );
    await ui.proof('11-kindle-view-send-form');
    await ui.click(byText('button', 'Send book'));
    await ui.until(
      `document.body.innerText.includes('accepted the book')`,
      'Kindle view send confirmation',
      20000,
    );
    await ui.proof('12-kindle-view-sent');
    assert.equal(google.messages.length, 2);
    const second = parseMessage(google.messages[1].body);
    assert.equal(second.to, kindleAddress);
    assert.equal(second.from, gmailAddress);
    assert.equal(sha(second.attachment), sha(epub));
    ui.pass(
      'Kindle view: the send form delivers the exact EPUB through Gmail',
      {
        from: second.from,
        sha256: sha(second.attachment),
      },
    );
    await desktop();

    // 5. Every admin Gmail endpoint refuses the Reader.
    const refusals = {};
    for (const [method, route, body] of [
      ['GET', adminPath],
      ['POST', adminPath, { address: gmailAddress, clientId, clientSecret }],
      ['DELETE', adminPath],
      [
        'GET',
        `${adminPath}/callback?state=${consent.state}&code=synthetic-code`,
      ],
    ]) {
      const res = await ui.api(route, { method, body });
      assert.equal(res.status, 403, `${method} ${route}: ${res.text}`);
      assertNoCredential(res.text, `${method} ${route}`);
      refusals[`${method} ${route.split('?')[0]}`] = res.status;
    }
    assert.equal(senderRows().length, 1);
    assert.equal(google.revoked.length, 0);
    ui.pass('reader: every admin Gmail endpoint returns 403', refusals);

    if (relay) {
      const activeIs = (name) =>
        `document.querySelector('[aria-label="Active sender"]')?.innerText.includes(${JSON.stringify(name)})`;
      await useSession(ownerCookies);
      await ui.navigate('/settings/admin/kindle');
      await ui.until(method('SMTP'), 'SMTP setup choice');
      await ui.click(method('SMTP'));
      await ui.until(
        byText('button', 'Use Gmail settings'),
        'Gmail SMTP preset',
      );
      await ui.proof('smtp-01-setup');
      await ui.click(byText('button', 'Use Gmail settings'));
      assert.equal(
        await ui.evaluate("document.querySelector('#kindle-smtp-host').value"),
        'smtp.gmail.com',
      );
      assert.equal(
        await ui.evaluate("document.querySelector('#kindle-smtp-port').value"),
        '465',
      );
      await ui.fill(q('#kindle-smtp-host'), '127.0.0.1');
      await ui.fill(q('#kindle-smtp-port'), String(relay.port));
      await ui.fill(q('#kindle-smtp-from'), smtpAddress);
      await ui.fill(q('#kindle-smtp-username'), smtpAddress);
      await ui.fill(q('#kindle-smtp-password'), smtpPassword);
      await ui.proof('smtp-02-before-save');
      await ui.click(byText('button', 'Save and use SMTP'));
      await ui.until(activeIs(smtpAddress), 'SMTP selected immediately');
      await ui.proof('smtp-03-saved');
      await scrollTo('[aria-label="Active sender"]', 'center');
      await ui.proof('smtp-04-active');
      const saved = await ui.api(smtpPath);
      assert.equal(saved.json.activeSender, 'smtp');
      assert.equal(saved.json.smtp.passwordSaved, true);
      assertNoCredential(saved.text, 'SMTP status');
      assert.equal((await ui.api(adminPath)).json.connected, true);

      await ui.navigate('/settings/admin/kindle');
      await ui.until(activeIs(smtpAddress), 'SMTP still selected after reload');
      assert.equal(
        await ui.evaluate(
          "document.querySelector('#kindle-smtp-password').value",
        ),
        '',
      );
      await useSession(readerCookies);
      assert.equal((await ui.api(smtpPath)).status, 403);
      assert.equal(
        (await ui.api('/api/kindle')).json.senderAddress,
        smtpAddress,
      );
      await ui.navigate(`/books/${book.id}`);
      await ui.until(
        byText('button', 'Send to Kindle'),
        'reader can send using SMTP',
      );
      await ui.click(byText('button', 'Send to Kindle'));
      await ui.until(
        `document.querySelector('[aria-label="Send to Kindle"]')?.innerText.includes(${JSON.stringify(smtpAddress)})`,
        'send dialog names SMTP address',
      );
      await ui.click(byText('button', 'Send book'));
      await ui.until(
        `document.querySelector('[aria-label="Send to Kindle"] [role=status]')?.innerText.includes('accepted the book')`,
        'SMTP accepted the book',
        20000,
      );
      await ui.proof('smtp-05-reader-sent');
      assert.equal(relay.messages.length, 1);
      const smtp = parseMessage(relay.messages[0]);
      assert.equal(smtp.from, smtpAddress);
      assert.equal(smtp.to, kindleAddress);
      assert.equal(sha(smtp.attachment), sha(epub));
      assert.equal(google.messages.length, 2);
      ui.pass(
        'SMTP settings persist and a reader delivers the exact EPUB over authenticated STARTTLS',
      );

      await useSession(ownerCookies);
      await ui.navigate('/settings/admin/kindle');
      await ui.until(method('Gmail OAuth'), 'Gmail setup choice');
      await ui.click(method('Gmail OAuth'));
      await ui.until(
        byText('button', 'Use Gmail OAuth for deliveries'),
        'Gmail switch available',
      );
      await ui.click(byText('button', 'Use Gmail OAuth for deliveries'));
      await ui.until(activeIs(gmailAddress), 'Gmail selected again');
      assert.equal((await ui.api(smtpPath)).json.smtp.from, smtpAddress);
      await ui.click(method('SMTP'));
      await ui.click(byText('button', 'Remove saved SMTP'));
      await ui.until(
        q('[role="alertdialog"]'),
        'Remove SMTP confirmation dialog',
      );
      await ui.click(byText('[role="alertdialog"] button', 'Remove SMTP'));
      await ui.until(
        q('#kindle-smtp-host') +
          ' && document.querySelector("#kindle-smtp-host").value === ""',
        'saved SMTP removed',
      );
      assert.equal((await ui.api(smtpPath)).json.smtp, null);
      assert.equal(
        (await ui.api('/api/kindle')).json.senderAddress,
        gmailAddress,
      );
      ui.pass(
        'admin switches back to Gmail without reconnecting and removes the saved SMTP relay',
      );
    }

    // 6. The owner disconnects, and the Reader is told to ask an admin.
    await useSession(ownerCookies);
    await ui.navigate('/settings/admin/kindle');
    await ui.until(
      byText('button', 'Disconnect Gmail'),
      'Disconnect Gmail button',
    );
    await ui.click(byText('button', 'Disconnect Gmail'));
    await ui.until(
      q('[role="alertdialog"]'),
      'Disconnect Gmail confirmation dialog',
    );
    await ui.click(byText('[role="alertdialog"] button', 'Disconnect Gmail'));
    await ui.until(
      `document.body.innerText.includes('Gmail is disconnected, and Google revoked') && document.body.innerText.includes('Not connected')`,
      'disconnected notice',
    );
    await ui.evaluate(
      `[...document.querySelectorAll('[role=status]')].find(el=>el.innerText.includes('Gmail is disconnected')).scrollIntoView({block:'center'})`,
    );
    await ui.proof('13-admin-disconnected');
    assert.deepEqual(google.revoked, [refreshToken]);
    assert.equal(senderRows().length, 0);

    await useSession(readerCookies);
    await ui.navigate('/settings/connections');
    await ui.until(
      `document.body.innerText.includes('Ask a Delb admin to set up Send to Kindle.')`,
      'Reader is told to ask an admin',
    );
    await ui.proof('14-reader-ask-an-admin');
    const gone = await ui.api('/api/kindle');
    assert.deepEqual(gone.json, {
      available: false,
      maxAttachmentBytes: 0,
      sender: '',
      senderAddress: '',
    });
    await kindleDevice();
    await ui.navigate(`/kindle/books/${book.id}`);
    await ui.until(
      `document.querySelector('#send-to-kindle')?.innerText.includes('Ask a Delb admin to set up Send to Kindle.')`,
      'Kindle view tells the Reader to ask an admin',
    );
    await scrollTo('#send-to-kindle');
    await ui.proof('15-kindle-view-ask-an-admin');
    await desktop();
    ui.pass(
      'disconnect: Google got the revoke, and Readers are told to ask an admin',
      {
        revoked: google.revoked.length,
        api: gone.json,
      },
    );

    // 7. A grant with an extra scope is refused and revoked.
    await useSession(ownerCookies);
    google.scope = `${sendScope} https://www.googleapis.com/auth/gmail.readonly`;
    await ui.navigate('/settings/admin/kindle');
    await ui.until(method('Gmail OAuth'), 'Gmail setup choice');
    await ui.click(method('Gmail OAuth'));
    await ui.until(byText('button', 'Connect Gmail'), 'Connect Gmail button');
    await ui.fill(q('input[placeholder="delb-books@gmail.com"]'), gmailAddress);
    await ui.fill(
      q('input[placeholder="1234-abc.apps.googleusercontent.com"]'),
      clientId,
    );
    await ui.fill(q('input[type="password"]'), clientSecret);
    await ui.click(byText('button', 'Connect Gmail'));
    await ui.until(q('#allow'), 'fake Google consent screen');
    await ui.click(q('#allow'));
    await ui.until(
      `document.querySelector('[role=alert]')?.innerText.includes('Google granted more than permission to send email')`,
      'scope refusal error',
    );
    await scrollTo('#kindle-gmail-heading');
    await ui.proof('16-extra-scope-refused');
    assert.equal(senderRows().length, 0);
    assert.equal(google.revoked.length, 2);
    assert.equal((await ui.api(adminPath)).json.connected, false);
    ui.pass(
      'refusal: an extra scope is revoked at Google and nothing is stored',
      {
        revoked: google.revoked.length,
      },
    );

    assert.ok(
      !ui.consoleLines.some((l) => l.startsWith('EXCEPTION')),
      `no uncaught page exceptions:\n${ui.consoleLines.join('\n')}`,
    );
    ui.pass('no uncaught page exceptions during the journey');
  });
} finally {
  fake.close();
  relay?.close();
}

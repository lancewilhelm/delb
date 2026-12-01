import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:net';
import { createSecureContext, TLSSocket } from 'node:tls';

// A loopback SMTP relay with required STARTTLS and PLAIN authentication.
export async function startSMTPRelay({ dir, username, password }) {
  const secureContext = createSecureContext({
    cert: await readFile(`${dir}/cert.pem`),
    key: await readFile(`${dir}/key.pem`),
  });
  const auth = Buffer.from(`\x00${username}\x00${password}`).toString('base64');
  const messages = [];
  const sockets = new Set();
  const server = createServer((socket) => {
    sockets.add(socket);
    socket.setTimeout(10000, () => socket.destroy());
    socket.once('close', () => sockets.delete(socket));
    socket.on('error', () => socket.destroy());
    socket.write('220 Loopback SMTP fixture\r\n');
    let greeting = '';
    function startTLS(chunk) {
      greeting += chunk.toString();
      const end = greeting.indexOf('\r\n');
      if (end === -1) return;
      const line = greeting.slice(0, end);
      greeting = greeting.slice(end + 2);
      if (line.startsWith('EHLO ')) {
        socket.write('250-loopback\r\n250 STARTTLS\r\n');
      } else if (line === 'STARTTLS') {
        socket.removeListener('data', startTLS);
        socket.write('220 Begin TLS\r\n');
        handleTLS(new TLSSocket(socket, { isServer: true, secureContext }));
      } else {
        socket.end('530 STARTTLS required\r\n');
      }
    }
    socket.on('data', startTLS);
  });

  function handleTLS(socket) {
    let incoming = '';
    let message = null;
    let authenticated = false;
    socket.on('error', () => socket.destroy());
    socket.on('data', (chunk) => {
      incoming += chunk.toString('latin1');
      for (
        let end = incoming.indexOf('\r\n');
        end >= 0;
        end = incoming.indexOf('\r\n')
      ) {
        const line = incoming.slice(0, end);
        incoming = incoming.slice(end + 2);
        if (message !== null) {
          if (line === '.') {
            messages.push(Buffer.from(message, 'latin1'));
            message = null;
            socket.write('250 Message accepted\r\n');
          } else {
            message += `${line}\r\n`;
          }
        } else if (line.startsWith('EHLO ')) {
          socket.write('250-loopback\r\n250 AUTH PLAIN\r\n');
        } else if (line === `AUTH PLAIN ${auth}`) {
          authenticated = true;
          socket.write('235 Authenticated\r\n');
        } else if (!authenticated) {
          socket.end('535 Authentication required\r\n');
        } else if (
          line.startsWith('MAIL FROM:') ||
          line.startsWith('RCPT TO:')
        ) {
          socket.write('250 OK\r\n');
        } else if (line === 'DATA') {
          message = '';
          socket.write('354 End with dot\r\n');
        } else {
          socket.end('500 Unexpected SMTP command\r\n');
        }
      }
    });
  }

  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const address = server.address();
  assert.ok(address && typeof address === 'object');
  return {
    port: address.port,
    messages,
    close() {
      for (const socket of sockets) socket.destroy();
      server.close();
    },
  };
}

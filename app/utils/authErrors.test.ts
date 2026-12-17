import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  getLoginErrorMessage,
  getRegisterErrorMessage,
  isUntrustedAddressError,
  UNTRUSTED_ADDRESS_MESSAGE,
} from './authErrors';

const untrusted = {
  message: 'Invalid origin',
  code: 'INVALID_ORIGIN',
  status: 403,
};

test('both auth forms explain an untrusted address', () => {
  assert.equal(getRegisterErrorMessage(untrusted), UNTRUSTED_ADDRESS_MESSAGE);
  assert.equal(getLoginErrorMessage(untrusted), UNTRUSTED_ADDRESS_MESSAGE);
  assert.equal(isUntrustedAddressError(untrusted), true);
});

test('login keeps the generic message for wrong credentials', () => {
  const wrong = { message: 'Invalid email or password', status: 401 };
  assert.equal(
    getLoginErrorMessage(wrong),
    'Invalid email or password. Please try again.',
  );
  assert.equal(isUntrustedAddressError(wrong), false);
});

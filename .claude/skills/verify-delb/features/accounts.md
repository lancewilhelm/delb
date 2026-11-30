# Accounts

A visitor to a fresh installation registers the first account, which becomes the system owner. Later visitors register as Readers while registration stays open. Anyone with an account signs in at `/login`. Guests are sent to `/register` or `/login` and cannot read the API.

## Sub-features

- `acct-redirect`: a guest on a fresh installation is sent to `/register`.
- `acct-register`: the register form creates an account, signs it in, and opens the dashboard.
- `acct-owner`: the first account has the `owner` role, and later ones have `reader`.
- `acct-login`: the login form signs in an existing account and restores its settings.
- `acct-guest-api`: `GET /api/books` returns 401 without a session.

## How to get to it (user POV)

- Open `/` on a fresh installation. It redirects to `/register`.
- Open `/register` directly, or use the link from the login page.
- Open `/login` and enter an email and password.

## Driving it with cdp.mjs

Preconditions:

- A fresh run (no accounts) for `acct-redirect` and `acct-owner`. Any run for `acct-login`.

- **Redirect.** `ui.navigate('/')`, then `ui.until("location.pathname === '/register'")`.
- **Register.** `ui.fill(q('input[placeholder="name"]'), ...)`, and the same for `email`, `password`, and `retype password`. Then `ui.click(byText('button', 'Register'))`. The path becomes `/`, and the owner sees `byLabel('Add book')`.
- **Role.** `ui.api('/api/auth/get-session')` returns `json.user.role === 'owner'` for the first account. A second account registered through the API in a new browser context gets `reader` and does not see `Add book`.
- **Login.** In a new journey (a new Chrome profile), `ui.navigate('/login')`. Fill `input[placeholder="email"]` and `input[placeholder="password"]`, then click `byText('button', 'Login')`. The path becomes `/`.
- **Proof.** `proof()` before submitting and on the dashboard. Include the `get-session` role in `pass()` details.

## Gotchas

- The register and login inputs have only placeholders, no labels. Use `input[placeholder="..."]`.
- Passwords need at least six characters, and the two password fields must match. The submit button does not turn off for a mismatch; an error appears through `AuthFormError` instead.
- Sign-up and sign-in are rate limited. API setup should use `review/fetch-auth.mjs`, which retries on 429.
- Only the first account is the owner. A run that already has an account cannot prove `acct-owner` or `acct-redirect`; launch a fresh run.
- The server's auth secret is generated at launch, so sessions do not survive a relaunch.

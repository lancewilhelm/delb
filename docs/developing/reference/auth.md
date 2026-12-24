# Auth UI error handling

The guest-only auth pages use inline error messages instead of `alert()` popups.

## Where it lives

- Login page: [`app/pages/login.vue`](../../../app/pages/login.vue)
- Register page: [`app/pages/register.vue`](../../../app/pages/register.vue)
- Error message mapping helpers: [`app/utils/authErrors.ts`](../../../app/utils/authErrors.ts)
- Non-shifting error UI (reserved space and fade): [`app/components/AuthFormError.vue`](../../../app/components/AuthFormError.vue)
- Backend auth endpoints: [`internal/auth/handlers.go`](../../../internal/auth/handlers.go)

## Notes

- Login errors avoid leaking account details by returning a generic invalid-credentials message.
- Register errors map common backend failures (duplicate email, registration closed, rate limit) to readable messages.
- Both pages map `INVALID_ORIGIN` to a message that names `BETTER_AUTH_URL` and `BETTER_AUTH_TRUSTED_ORIGINS`, because the cause is the server's setup rather than the form input. That message stays until the next submit; other messages clear after five seconds. The server logs a warning with the request's origin and the expected origin.
- `AuthFormError` reserves vertical space so the form does not jump when an error appears or clears.

## Admin user management

The admin settings UI under **Settings → Admin → Users** manages accounts (create, edit, ban, delete, and tag visibility rules). Editing an account supports:

- Updating user `name`, `email`, and `role`.
- Setting a new password directly.

Because Delb does not configure an email provider, there is no self-serve password-reset email flow. An administrator sets a new password and shares it out of band.

The server enforces who can manage whom in `loadAdminTarget` ([`store.go`](../../../internal/auth/store.go)): only the Owner can manage an Admin, and no one can manage the Owner through these endpoints. Setting an account's password deletes all of its sessions. When a person changes their own password, Delb deletes all of their sessions and issues a new one to the browser that made the change.

## Client address

The sign-in limits, the OPDS and KOSync login limits, session records, and logs use the address from [`internal/clientip`](../../../internal/clientip/clientip.go). It is the peer address unless the peer is listed in `DELB_TRUSTED_PROXIES`. For a trusted peer, Delb reads `X-Forwarded-For` from right to left and takes the first address that is not a trusted proxy.

Implementation:

- UI: [`app/components/Settings/SettingsAdminUsers.vue`](../../../app/components/Settings/SettingsAdminUsers.vue)
- API: [`internal/auth/handlers.go`](../../../internal/auth/handlers.go) and [`internal/users/tag_rules.go`](../../../internal/users/tag_rules.go)

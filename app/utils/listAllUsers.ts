import type { AuthResult, ListUsersPayload, User } from './authClient';

const PAGE_SIZE = 100;
/** Stops a server that never reports an end. */
const MAX_USERS = 10_000;

type ListUsers = (options: {
  query: { limit: number; offset: number };
}) => Promise<AuthResult<ListUsersPayload>>;

/** Load every page of the accounts, or report the first error. */
export async function listAllUsers(listUsers: ListUsers) {
  // Keyed by ID, because a new account moves the later pages by one.
  const users = new Map<string, User>();
  let offset = 0;
  let truncated = false;
  while (true) {
    const { data, error } = await listUsers({
      query: { limit: PAGE_SIZE, offset },
    });
    if (error) return { users: [], truncated: false, error };
    const page = data?.users ?? [];
    for (const user of page) users.set(user.id, user);
    offset += page.length;
    const total = data?.total;
    if (!page.length) break;
    if (total == null ? page.length < PAGE_SIZE : offset >= total) break;
    if (offset >= MAX_USERS) {
      truncated = true;
      break;
    }
  }
  return { users: [...users.values()], truncated, error: null };
}

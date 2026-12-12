export interface Session {
  id: string;
  token?: string;
  userId: string;
  expiresAt: string | Date;
  createdAt: string | Date;
  updatedAt: string | Date;
  ipAddress?: string | null;
  userAgent?: string | null;
  impersonatedBy?: string | null;
}

export interface User {
  id: string;
  name: string;
  email: string;
  emailVerified: boolean;
  image?: string | null;
  createdAt: string | Date;
  updatedAt: string | Date;
  role?: string | null;
  banned?: boolean | null;
  banReason?: string | null;
  banExpires?: string | Date | null;
}

export interface AuthError {
  message: string;
  code?: string;
  status?: number;
}

export interface AuthResult<T = unknown> {
  data: T | null;
  error: AuthError | null;
}

export interface SessionPayload {
  session: Session;
  user: User;
}

export interface ListUsersPayload {
  users: User[];
  total?: number;
  limit?: number;
  offset?: number;
}

export type AuthFetcher = <T>(
  url: string,
  options?: {
    method?: 'GET' | 'POST';
    body?: Record<string, unknown>;
    query?: Record<string, string | number | boolean | undefined>;
    credentials?: RequestCredentials;
  },
) => Promise<T>;

export function extractAuthError(err: unknown): AuthError {
  if (!err || typeof err !== 'object') {
    return { message: typeof err === 'string' ? err : 'Request failed' };
  }

  const record = err as {
    data?: unknown;
    statusCode?: unknown;
    status?: unknown;
    response?: { status?: unknown; _data?: unknown };
    message?: unknown;
  };

  const payload =
    record.data && typeof record.data === 'object'
      ? (record.data as Record<string, unknown>)
      : record.response?._data && typeof record.response._data === 'object'
        ? (record.response._data as Record<string, unknown>)
        : undefined;

  const status =
    typeof record.statusCode === 'number'
      ? record.statusCode
      : typeof record.status === 'number'
        ? record.status
        : typeof record.response?.status === 'number'
          ? record.response.status
          : undefined;

  const code = typeof payload?.code === 'string' ? payload.code : undefined;
  const message =
    typeof payload?.message === 'string' && payload.message.trim()
      ? payload.message
      : typeof payload?.error === 'string' && payload.error.trim()
        ? payload.error
        : typeof record.message === 'string' && record.message.trim()
          ? record.message
          : 'Request failed';

  return { message, code, status };
}

export function createDelbAuthClient(fetcher: AuthFetcher) {
  async function request<T>(
    path: string,
    options?: {
      method?: 'GET' | 'POST';
      body?: Record<string, unknown>;
      query?: Record<string, string | number | boolean | undefined>;
    },
  ): Promise<AuthResult<T>> {
    try {
      const data = await fetcher<T>(`/api/auth${path}`, {
        method: options?.method ?? 'GET',
        body: options?.body,
        query: options?.query,
        credentials: 'include',
      });
      return { data: data ?? null, error: null };
    } catch (err) {
      return { data: null, error: extractAuthError(err) };
    }
  }

  const post = <T>(path: string, body: Record<string, unknown>) =>
    request<T>(path, { method: 'POST', body });

  return {
    getSession: () => request<SessionPayload | null>('/get-session'),

    signIn: {
      email: (body: { email: string; password: string }) =>
        post<SessionPayload>('/sign-in/email', body),
    },

    signUp: {
      email: (body: { email: string; password: string; name: string }) =>
        post<SessionPayload>('/sign-up/email', body),
    },

    signOut: () => post<{ success: boolean }>('/sign-out', {}),

    changePassword: (body: {
      currentPassword: string;
      newPassword: string;
      revokeOtherSessions?: boolean;
    }) =>
      post<{ token?: string | null; user?: User }>('/change-password', body),

    changeEmail: (body: { newEmail: string; callbackURL?: string }) =>
      post<{ status: boolean; user?: User }>('/change-email', body),

    updateUser: (body: { name?: string; image?: string | null }) =>
      post<{ status: boolean }>('/update-user', body),

    admin: {
      listUsers: (options?: {
        query?: {
          limit?: number;
          offset?: number;
          searchValue?: string;
        };
      }) =>
        request<ListUsersPayload>('/admin/list-users', {
          method: 'GET',
          query: options?.query,
        }),

      createUser: (body: {
        email: string;
        password: string;
        name: string;
        role?: string;
      }) => post<{ user: User }>('/admin/create-user', body),

      removeUser: (body: { userId: string }) =>
        post<{ success: boolean }>('/admin/remove-user', body),

      banUser: (body: {
        userId: string;
        banReason?: string;
        banExpiresIn?: number;
      }) => post<{ user: User }>('/admin/ban-user', body),

      unbanUser: (body: { userId: string }) =>
        post<{ user: User }>('/admin/unban-user', body),

      updateUser: (body: { userId: string; data: Record<string, unknown> }) =>
        post<User>('/admin/update-user', body),

      setUserPassword: (body: { userId: string; newPassword: string }) =>
        post<{ status: boolean }>('/admin/set-user-password', body),
    },
  };
}

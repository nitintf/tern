/** A signed-in device, as GET /auth/sessions returns it. */
export type Session = {
  id: string;
  user_agent: string;
  ip: string;
  created_at: string;
  last_seen_at: string;
  /** The session making this request. */
  current: boolean;
};

/** A login provider, as GET /auth/connections returns it. */
export type Connection = {
  provider: string;
  /** Users can sign in with it on this server. */
  enabled: boolean;
  /** When it was linked to this account, or null. */
  connected_at: string | null;
};

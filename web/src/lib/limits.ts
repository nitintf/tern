// Limits the API enforces, mirrored so forms can check before sending.
// The API has the final word; keep these in step with the Go code.

/** internal/auth/magic.go: sign-in codes, and how long they and links work. */
export const LOGIN_CODE_LENGTH = 6;
export const LOGIN_TTL_MINUTES = 15;

/** internal/link/alias.go */
export const ALIAS_MIN = 3;
export const ALIAS_MAX = 50;
/** Generated codes are this long; a custom alias of this length needs - or _. */
export const GENERATED_CODE_LENGTH = 7;

/** internal/link: the longest destination URL accepted. */
export const URL_MAX = 2048;

// Feature flags of the web: one constant per feature, the same as the backend's
// (backend/internal/feature). A flag changes only with a deploy; the list is the history of
// features. See docs/architecture.md#feature-flags.

// sign_in: signing in with Google and Apple, sessions and signing out. Story #71.
// Declared false 2026-12-13.
export const SIGN_IN = false;

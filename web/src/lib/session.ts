import { ApiError } from "./api/client";

export const RETURN_TO_KEY = "herdr.return_to";
const NO_LOGIN_ROUTES = ["/login", "/setup"];

// Only a missing session sends you to login; a wrong passphrase stays an inline error.
export const isSessionExpired = (err: unknown) => err instanceof ApiError && err.status === 401 && err.code === "unauthenticated";

export const shouldSendToLogin = (err: unknown, pathname: string) => isSessionExpired(err) && !NO_LOGIN_ROUTES.some((r) => pathname.startsWith(r));

export function goToLogin() {
  sessionStorage.setItem(RETURN_TO_KEY, window.location.pathname);
  // Hard navigation drops every cached query that belonged to the expired session.
  // eslint-disable-next-line @next/next/no-location-assign-relative-destination
  window.location.href = "/login";
}

export function handleApiError(err: unknown) {
  if (shouldSendToLogin(err, window.location.pathname)) goToLogin();
}

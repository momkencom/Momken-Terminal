/** A 4xx response still proves the API server is reachable; 5xx means unhealthy. */
export function isApiReachable(status: number): boolean {
  return status >= 200 && status < 500;
}

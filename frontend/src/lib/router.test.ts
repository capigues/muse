import { describe, expect, it } from "vitest";
import { parseRoute, routeToPath, type Route } from "./router";

describe("parseRoute", () => {
  it.each<{ path: string; want: Route }>([
    { path: "/", want: { name: "discover" } },
    { path: "", want: { name: "discover" } },
    { path: "/library", want: { name: "library" } },
    { path: "/library/", want: { name: "library" } },
    { path: "/studio", want: { name: "studio" } },
    { path: "/admin", want: { name: "admin" } },
    { path: "/mixtapes/abc-123", want: { name: "mixtape", id: "abc-123" } },
    { path: "/artists/dj_muse", want: { name: "artist", username: "dj_muse" } },
    { path: "/artists/dj%20muse/", want: { name: "artist", username: "dj muse" } },
    { path: "/unknown/path/here", want: { name: "discover" } },
    { path: "/artists/%E0%A4%A", want: { name: "discover" } },
  ])("parses $path", ({ path, want }) => {
    expect(parseRoute(path)).toEqual(want);
  });
});

describe("routeToPath", () => {
  it.each<{ route: Route; want: string }>([
    { route: { name: "discover" }, want: "/" },
    { route: { name: "library" }, want: "/library" },
    { route: { name: "studio" }, want: "/studio" },
    { route: { name: "admin" }, want: "/admin" },
    { route: { name: "mixtape", id: "abc-123" }, want: "/mixtapes/abc-123" },
    { route: { name: "artist", username: "dj_muse" }, want: "/artists/dj_muse" },
  ])("serializes $route.name to $want and round-trips", ({ route, want }) => {
    const path = routeToPath(route);
    expect(path).toBe(want);
    expect(parseRoute(path)).toEqual(route);
  });
});

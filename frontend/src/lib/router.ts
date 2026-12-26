export type Route =
  | { name: "discover" }
  | { name: "library" }
  | { name: "studio" }
  | { name: "admin" }
  | { name: "mixtape"; id: string }
  | { name: "artist"; username: string };

export function parseRoute(pathname: string): Route {
  const clean = pathname.replace(/\/+$/, "") || "/";
  const parts = clean.split("/").filter(Boolean);

  if (parts.length === 0) return { name: "discover" };
  if (parts.length === 1) {
    switch (parts[0]) {
      case "library":
        return { name: "library" };
      case "studio":
        return { name: "studio" };
      case "admin":
        return { name: "admin" };
      default:
        return { name: "discover" };
    }
  }

  if (parts.length === 2) {
    const param = safeDecode(parts[1]);
    if (!param) return { name: "discover" };
    if (parts[0] === "mixtapes") return { name: "mixtape", id: param };
    if (parts[0] === "artists") return { name: "artist", username: param };
  }

  return { name: "discover" };
}

export function routeToPath(route: Route): string {
  switch (route.name) {
    case "discover":
      return "/";
    case "library":
      return "/library";
    case "studio":
      return "/studio";
    case "admin":
      return "/admin";
    case "mixtape":
      return `/mixtapes/${encodeURIComponent(route.id)}`;
    case "artist":
      return `/artists/${encodeURIComponent(route.username)}`;
  }
}

function safeDecode(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return "";
  }
}

export async function onRequest({ request, env }) {
  if (!["GET", "HEAD"].includes(request.method)) {
    return new Response("Method not allowed", { status: 405 });
  }

  if (!env.POOL_ORIGIN) {
    return Response.json(
      { error: "Pool API upstream is not configured." },
      { status: 503 }
    );
  }

  let origin;

  try {
    origin = new URL(env.POOL_ORIGIN);

    if (
      origin.protocol !== "https:" ||
      origin.username ||
      origin.password ||
      origin.pathname !== "/" ||
      origin.search ||
      origin.hash
    ) {
      throw new Error("Invalid upstream origin");
    }
  } catch {
    return Response.json(
      { error: "Invalid pool API configuration." },
      { status: 503 }
    );
  }

  const incoming = new URL(request.url);

  if (!incoming.pathname.startsWith("/api/")) {
    return new Response("Not found", { status: 404 });
  }

  const target = new URL(
    incoming.pathname + incoming.search,
    origin.origin
  );

  return fetch(target.toString(), {
    method: request.method,
    headers: {
      Accept: request.headers.get("Accept") || "application/json"
    },
    redirect: "manual"
  });
}

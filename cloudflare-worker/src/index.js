import { connect } from "cloudflare:sockets";

const encoder = new TextEncoder();
const decoder = new TextDecoder();
const MAX_RESPONSE_BYTES = 5 * 1024 * 1024;
const HEADER_LIMIT = 64 * 1024;
const CRLF = new Uint8Array([13, 10]);
const HEADER_END = new Uint8Array([13, 10, 13, 10]);

function findBytes(data, needle, start = 0) {
  for (let i = start; i <= data.length - needle.length; i++) {
    let match = true;
    for (let j = 0; j < needle.length; j++) {
      if (data[i + j] !== needle[j]) {
        match = false;
        break;
      }
    }
    if (match) return i;
  }
  return -1;
}

function joinBytes(parts, total) {
  const result = new Uint8Array(total);
  let offset = 0;
  for (const part of parts) {
    result.set(part, offset);
    offset += part.length;
  }
  return result;
}

async function readAll(reader) {
  const parts = [];
  let total = 0;

  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    if (!value) continue;

    total += value.length;
    if (total > MAX_RESPONSE_BYTES + HEADER_LIMIT) {
      throw new Error("Upstream response exceeds size limit");
    }
    parts.push(value);
  }

  return joinBytes(parts, total);
}

function decodeChunked(data) {
  const parts = [];
  let total = 0;
  let offset = 0;

  while (true) {
    const lineEnd = findBytes(data, CRLF, offset);
    if (lineEnd < 0) throw new Error("Invalid chunked response");

    const line = decoder.decode(data.subarray(offset, lineEnd));
    const size = Number.parseInt(line.split(";")[0].trim(), 16);
    if (!Number.isFinite(size) || size < 0) {
      throw new Error("Invalid chunk size");
    }

    offset = lineEnd + 2;

    if (size === 0) {
      if (data[offset] === 13 && data[offset + 1] === 10) {
        return joinBytes(parts, total);
      }
      const trailerEnd = findBytes(data, HEADER_END, offset);
      if (trailerEnd < 0) throw new Error("Incomplete chunk trailers");
      return joinBytes(parts, total);
    }

    if (offset + size + 2 > data.length) {
      throw new Error("Incomplete response chunk");
    }

    parts.push(data.subarray(offset, offset + size));
    total += size;
    offset += size;

    if (data[offset] !== 13 || data[offset + 1] !== 10) {
      throw new Error("Invalid chunk terminator");
    }
    offset += 2;
  }
}

function parseHttpResponse(raw, requestMethod) {
  const headerEnd = findBytes(raw, HEADER_END);
  if (headerEnd < 0 || headerEnd > HEADER_LIMIT) {
    throw new Error("Invalid upstream HTTP headers");
  }

  const headerText = decoder.decode(raw.subarray(0, headerEnd));
  const lines = headerText.split("\r\n");
  const statusMatch = lines[0].match(/^HTTP\/\d(?:\.\d)?\s+(\d{3})(?:\s+(.*))?$/);

  if (!statusMatch) throw new Error("Invalid upstream HTTP status");

  const status = Number(statusMatch[1]);
  const statusText = statusMatch[2] || "";
  const headers = new Headers();
  let contentLength = null;
  let chunked = false;

  for (const line of lines.slice(1)) {
    const colon = line.indexOf(":");
    if (colon <= 0) continue;

    const name = line.slice(0, colon).trim();
    const value = line.slice(colon + 1).trim();
    const lower = name.toLowerCase();

    if (lower === "content-length") {
      contentLength = Number(value);
    }
    if (lower === "transfer-encoding" && value.toLowerCase().includes("chunked")) {
      chunked = true;
    }

    if ([
      "connection", "keep-alive", "proxy-connection",
      "transfer-encoding", "trailer", "upgrade"
    ].includes(lower)) continue;

    headers.append(name, value);
  }

  let body = raw.subarray(headerEnd + 4);

  if (requestMethod === "HEAD" || status === 204 || status === 205 || status === 304) {
    body = null;
  } else if (chunked) {
    body = decodeChunked(body);
    headers.set("Content-Length", String(body.length));
  } else if (contentLength !== null) {
    if (!Number.isSafeInteger(contentLength) || contentLength < 0 ||
        body.length < contentLength) {
      throw new Error("Invalid upstream content length");
    }
    body = body.subarray(0, contentLength);
  }

  return new Response(body, { status, statusText, headers });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (!url.pathname.startsWith("/api/")) {
      return new Response("Not found", { status: 404 });
    }

    if (!["GET", "HEAD"].includes(request.method)) {
      return new Response("Method not allowed", { status: 405 });
    }

    const accept = request.headers.get("Accept") || "application/json";
    if (accept.includes("\r") || accept.includes("\n") || accept.length > 512) {
      return new Response("Invalid request header", { status: 400 });
    }

    const hostname = env.OPENPORT_HOST || "openport.pw";
    const port = Number(env.OPENPORT_PORT || "22212");

    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      return Response.json({ error: "Invalid upstream configuration." }, { status: 503 });
    }

    let socket;
    let upstreamPreview = "";

    try {
      socket = connect(
        { hostname, port },
        { allowHalfOpen: true }
      );

      await socket.opened;

      const writer = socket.writable.getWriter();
      const target = url.pathname + url.search;
      const rawRequest =
        `${request.method} ${target} HTTP/1.1\r\n` +
        `Host: ${hostname}:${port}\r\n` +
        `Accept: ${accept}\r\n` +
        "Connection: close\r\n\r\n";

      await writer.write(encoder.encode(rawRequest));
      await writer.close();
      writer.releaseLock();

      const reader = socket.readable.getReader();
      const rawResponse = await readAll(reader);
      reader.releaseLock();
      upstreamPreview = decoder.decode(rawResponse.subarray(0, 512));

      return parseHttpResponse(rawResponse, request.method);
    } catch (error) {
      console.error("MIDNIGHT API bridge failure:", String(error));
      return Response.json(
        {
          error: "MIDNIGHT API upstream is temporarily unavailable.",
          diagnostic: String(error).slice(0, 300),
          upstreamPreview: JSON.stringify(upstreamPreview)
        },
        { status: 502 }
      );
    } finally {
      if (socket) {
        try {
          await socket.close();
        } catch {
          // The connection may already be closed.
        }
      }
    }
  }
};

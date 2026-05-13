import { NextRequest, NextResponse } from "next/server";

const gatewayBase = process.env.GATEWAY_SERVICE_URL || "http://localhost:8080";

async function proxy(req: NextRequest, params: string[]) {
  const path = params.join("/");
  const targetURL = `${gatewayBase}/v1/${path}${req.nextUrl.search}`;

  // Forward headers except hop-by-hop ones.
  const headers = new Headers(req.headers);
  headers.delete("host");
  headers.delete("connection");

  const isBodyless = req.method === "GET" || req.method === "HEAD";
  const body = isBodyless ? undefined : await req.arrayBuffer();

  const upstream = await fetch(targetURL, {
    method: req.method,
    headers,
    body,
    redirect: "manual",
  });

  // Pass through status, headers, and body.
  const respHeaders = new Headers(upstream.headers);
  return new NextResponse(upstream.body, {
    status: upstream.status,
    headers: respHeaders,
  });
}

export async function GET(req: NextRequest, { params }: { params: { path: string[] } }) {
  return proxy(req, params.path);
}

export async function POST(req: NextRequest, { params }: { params: { path: string[] } }) {
  return proxy(req, params.path);
}

export async function PUT(req: NextRequest, { params }: { params: { path: string[] } }) {
  return proxy(req, params.path);
}

export async function PATCH(req: NextRequest, { params }: { params: { path: string[] } }) {
  return proxy(req, params.path);
}

export async function DELETE(req: NextRequest, { params }: { params: { path: string[] } }) {
  return proxy(req, params.path);
}

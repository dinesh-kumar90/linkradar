/** @type {import('next').NextConfig} */
const nextConfig = {
  output: 'standalone',
  images: { unoptimized: true },
  // No rewrites needed; /api/* is handled by Next.js app route proxies.
};

export default nextConfig;

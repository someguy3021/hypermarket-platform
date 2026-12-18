# syntax=docker/dockerfile:1

# Dependency install runs through pnpm (the storefront's package manager —
# pnpm-lock.yaml is the single lockfile). Corepack reads the `packageManager`
# field from package.json, so the pnpm version is pinned with the repo.
FROM node:24-alpine AS deps
WORKDIR /app
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

FROM node:24-alpine AS build
WORKDIR /app
RUN corepack enable
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# Rewrites (assistant + seller proxies) are evaluated at build time and
# bake the gateway address into the server bundle.
ENV NEXT_TELEMETRY_DISABLED=1     GATEWAY_BASE_URL=http://gateway:8080
RUN pnpm run build

# Standalone server bundle, run as the unprivileged `node` user.
FROM node:24-alpine
WORKDIR /app
ENV NODE_ENV=production \
    PORT=3000 \
    HOSTNAME=0.0.0.0 \
    NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
# Next standalone does not include public/ — product placeholder SVGs live here.
COPY --from=build --chown=node:node /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]

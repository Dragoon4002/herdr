FROM node:22-alpine AS build
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
ARG NEXT_PUBLIC_API_MOCKS=0
ENV NEXT_TELEMETRY_DISABLED=1
RUN if [ "$NEXT_PUBLIC_API_MOCKS" = "1" ]; then pnpm build:mocks; else pnpm build; fi

FROM caddy:2-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /web/out /srv

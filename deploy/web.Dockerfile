FROM oven/bun:1-alpine AS build
WORKDIR /web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
ARG NEXT_PUBLIC_API_MOCKS=0
ENV NEXT_TELEMETRY_DISABLED=1
RUN if [ "$NEXT_PUBLIC_API_MOCKS" = "1" ]; then bun run build:mocks; else bun run build; fi

FROM caddy:2-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /web/out /srv

FROM oven/bun:1-slim
WORKDIR /app
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile --production
COPY agent.ts ./
ARG ROLE=researcher
ENV ROLE=$ROLE PORT=8080 NODE_ENV=production
EXPOSE 8080
USER bun
CMD ["bun", "agent.ts"]

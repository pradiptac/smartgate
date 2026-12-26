# One of the web apps: docker build -f deploy/web.Dockerfile --build-arg APP=admin-web .
# The addresses of the API and of the files are read when it starts, so one image fits all.
FROM node:24-alpine AS build
ARG APP
WORKDIR /src
RUN corepack enable
COPY . .
RUN pnpm install --frozen-lockfile --filter "$APP..."
RUN GATEPASS_CONTAINER=1 NEXT_TELEMETRY_DISABLED=1 pnpm --filter "$APP" build \
    && mkdir -p "/out/apps/$APP/.next" "apps/$APP/public" \
    && cp -r "apps/$APP/.next/standalone/." /out/ \
    && cp -r "apps/$APP/.next/static" "/out/apps/$APP/.next/static" \
    && cp -r "apps/$APP/public" "/out/apps/$APP/public" \
    && ln -s "apps/$APP/server.js" /out/server.js

FROM node:24-alpine
# Nothing here installs packages, so the tools for that would only be something to attack.
RUN apk upgrade --no-cache && rm -rf /usr/local/lib/node_modules /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack /opt/yarn*
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
COPY --from=build /out/ ./
USER node
EXPOSE 3000
CMD ["node", "server.js"]

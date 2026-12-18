ARG NODE_IMAGE=node:24.15.0-alpine
FROM ${NODE_IMAGE} AS builder
WORKDIR /build
COPY package.json package-lock.json ./
RUN npm ci --engine-strict
COPY . .
ENV NODE_OPTIONS=--max-old-space-size=8192
RUN npm run build

FROM ${NODE_IMAGE}
WORKDIR /app
COPY --from=builder /build/.output ./.output
EXPOSE 3000
ENV NODE_ENV=production
ENV NITRO_HOST=0.0.0.0
ENV NITRO_PORT=3000
CMD ["node", "--max-old-space-size=512", ".output/server/index.mjs"]

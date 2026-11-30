FROM node:20-alpine

RUN apk add --no-cache docker-cli git wget

WORKDIR /app
COPY package.json package-lock.json* ./
RUN npm install --omit=dev
COPY tsconfig.json ./
COPY src ./src
RUN npm install --include=dev && npx tsc && npm prune --omit=dev

EXPOSE 8088
CMD ["node", "dist/index.js"]

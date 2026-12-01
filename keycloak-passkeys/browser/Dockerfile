# Playwright's Chromium, plus certutil to trust the lab CA. The same image runs the two
# browsers (server.mjs) and the scenario runner (scenarios.mjs).
FROM mcr.microsoft.com/playwright:v1.65.1-noble

RUN apt-get update \
 && apt-get install -y --no-install-recommends libnss3-tools \
 && rm -rf /var/lib/apt/lists/*

WORKDIR /lab
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund
COPY *.mjs ./
COPY lib ./lib

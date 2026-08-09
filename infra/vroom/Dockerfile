FROM debian:bookworm-slim AS builder

ARG VROOM_RELEASE=v1.14.0
ARG VROOM_EXPRESS_RELEASE=v0.12.0
RUN apt-get update && apt-get install -y --no-install-recommends git build-essential g++ libssl-dev libasio-dev libglpk-dev pkg-config ca-certificates && rm -rf /var/lib/apt/lists/*
RUN git clone --branch ${VROOM_RELEASE} --single-branch --recurse-submodules https://github.com/VROOM-Project/vroom.git /vroom && make -C /vroom/src -j"$(nproc)"
RUN git clone --branch ${VROOM_EXPRESS_RELEASE} --single-branch https://github.com/VROOM-Project/vroom-express.git /vroom-express

FROM node:20-bookworm-slim
COPY --from=builder /vroom/bin/vroom /usr/local/bin/vroom
COPY --from=builder /vroom-express /srv/vroom-express
RUN apt-get update && apt-get install -y --no-install-recommends libssl3 libglpk40 curl && rm -rf /var/lib/apt/lists/* && cd /srv/vroom-express && npm install --omit=dev --ignore-scripts
COPY config.yml /srv/vroom-express/config.yml
WORKDIR /srv/vroom-express
ENV VROOM_ROUTER=osrm
HEALTHCHECK --start-period=15s CMD curl --fail --silent http://localhost:3000/health || exit 1
EXPOSE 3000
CMD ["npm", "start"]

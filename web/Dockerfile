# syntax=docker/dockerfile:1
#
# steam-insight · Web 端
#
# ★ 零运行时依赖：镜像里只有 Node + 源码（TypeScript 直接由 Node 的类型擦除运行，
#   没有构建步骤）。
# ★ 默认只监听 127.0.0.1；容器里必须用 HOST=0.0.0.0 才对外，
#   此时 **必须配 TOKEN** —— 没配就自动生成并打印在启动日志里。

FROM node:24-alpine

WORKDIR /app

ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=8788 \
    STEAM_INSIGHT_DATA=/data \
    NODE_OPTIONS=--enable-source-maps

COPY package.json ./
COPY src ./src
COPY public ./public

RUN mkdir -p /data && chown -R node:node /app /data

USER node
EXPOSE 8788
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD node -e "fetch('http://127.0.0.1:'+(process.env.PORT||8788)+'/api/health').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"

CMD ["node", "src/server.ts"]

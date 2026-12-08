FROM ghcr.io/felix2yu/base:alpine-3.24

WORKDIR /app
ENV FENGYUE_DATA_DIR=/app/data \
    APP_DATA_DIR=/app/data \
    TZ=Asia/Shanghai

RUN mkdir -p /app/data
COPY --chmod=755 bin/fengyue /app/fengyue

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O- http://127.0.0.1:8787/api/health >/dev/null || exit 1

# ENTRYPOINT 由公共基镜提供（PUID/PGID 降权后 exec）
CMD ["/app/fengyue", "-addr", ":8787"]

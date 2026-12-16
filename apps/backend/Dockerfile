# The release is compiled by deploy/build.sh. Build with deploy/dist/backend
# as the context. Packaging it on EC2 needs neither a compiler nor source code.
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY app ./app
COPY public ./public
COPY --chown=nonroot:nonroot storage ./storage
ENV SERVER_HOST=0.0.0.0 SERVER_PORT=8000 APP_ENV=production APP_DEBUG=false LOG_CHANNEL=stderr
EXPOSE 8000
ENTRYPOINT ["/app/app"]
CMD ["serve"]

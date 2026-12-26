# Saves the database and the files to another place, encrypted. See backup.sh.
FROM postgres:16-alpine
# gosu is for the server, which does not run here.
RUN apk upgrade --no-cache && apk add --no-cache restic busybox-extras tini && rm /usr/local/bin/gosu
COPY backup.sh /backup.sh
ENTRYPOINT ["/sbin/tini", "--", "/bin/sh", "/backup.sh"]
CMD ["run"]

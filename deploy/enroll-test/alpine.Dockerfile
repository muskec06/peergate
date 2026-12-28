# A bare Alpine with OpenRC, for scripts/enroll-test.sh. The packages are signed.
FROM alpine:3.22
RUN sed -i 's/https:/http:/' /etc/apk/repositories \
 && apk add --no-cache openrc iproute2 iptables \
 && sed -i '/getty/d' /etc/inittab
COPY boot.sh /boot.sh
CMD ["/bin/sh", "/boot.sh"]

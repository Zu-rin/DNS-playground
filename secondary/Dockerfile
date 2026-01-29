FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y \
    bind9 \
    bind9-utils \
    bind9-doc \
    dnsutils \
    && rm -rf /var/lib/apt/lists/*

# Create directories
RUN mkdir -p /var/cache/bind /var/log/bind /run/named
RUN chown -R bind:bind /var/cache/bind /var/log/bind /run/named

# Copy configuration files
COPY config/named.conf /etc/bind/named.conf
COPY config/named.conf.options /etc/bind/named.conf.options
COPY config/named.conf.local /etc/bind/named.conf.local

# Set permissions
RUN chown -R bind:bind /etc/bind

EXPOSE 53/udp 53/tcp

CMD ["/usr/sbin/named", "-g", "-c", "/etc/bind/named.conf", "-u", "bind"]

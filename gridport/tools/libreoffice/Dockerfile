# LibreOffice headless with python3-uno, for the fixtures and the acceptance of gridport (run.sh); never part of a
# program. LibreOffice comes from Debian 13 backports, the newest stable series a stable distribution carries, unpinned:
# backports keep only their newest version, and the version that made or accepted the files is recorded beside them
# (VERSION). The base image is pinned and moved by Dependabot.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0
RUN echo 'deb http://deb.debian.org/debian trixie-backports main' > /etc/apt/sources.list.d/backports.list && \
    apt-get update && \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends -t trixie-backports \
      libreoffice-calc-nogui python3-uno && \
    apt-get clean && rm -rf /var/lib/apt/lists/*
ENTRYPOINT ["python3", "-u", "/work/make.py"]
